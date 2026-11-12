package auth

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	testAccessTTL  = 15 * time.Minute
	testRefreshTTL = 30 * 24 * time.Hour
	testPassword   = "correct horse"
)

var testSecret = []byte("test-secret-test-secret-test-secret")

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// fakeDB хранит клиентов и токены в памяти и ведёт себя как настоящие репозитории
type fakeDB struct {
	mu        sync.Mutex
	clock     *clock
	customers []domain.Customer
	tokens    []domain.RefreshToken
}

type fakeCustomers struct{ db *fakeDB }

func (f fakeCustomers) Create(_ context.Context, c domain.Customer) (domain.Customer, error) {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	for _, existing := range f.db.customers {
		if existing.Email == c.Email {
			return domain.Customer{}, domain.ErrEmailTaken
		}
	}
	c.ID = int32(len(f.db.customers) + 1)
	c.CreatedAt = f.db.clock.Now()
	f.db.customers = append(f.db.customers, c)
	return c, nil
}

func (f fakeCustomers) ByID(_ context.Context, id int32) (domain.Customer, error) {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	for _, c := range f.db.customers {
		if c.ID == id {
			return c, nil
		}
	}
	return domain.Customer{}, domain.ErrNotFound
}

func (f fakeCustomers) ByEmail(_ context.Context, email string) (domain.Customer, error) {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	for _, c := range f.db.customers {
		if c.Email == email {
			return c, nil
		}
	}
	return domain.Customer{}, domain.ErrNotFound
}

type fakeTokens struct{ db *fakeDB }

func (f fakeTokens) Create(_ context.Context, t domain.RefreshToken) error {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	t.ID = int64(len(f.db.tokens) + 1)
	t.CreatedAt = f.db.clock.Now()
	f.db.tokens = append(f.db.tokens, t)
	return nil
}

func (f fakeTokens) RevokeActive(_ context.Context, hash []byte) (int32, error) {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	now := f.db.clock.Now()
	for i, t := range f.db.tokens {
		if bytes.Equal(t.TokenHash, hash) && t.RevokedAt == nil && t.ExpiresAt.After(now) {
			f.db.tokens[i].RevokedAt = &now
			return t.CustomerID, nil
		}
	}
	return 0, domain.ErrNotFound
}

func (f fakeTokens) ByHash(_ context.Context, hash []byte) (domain.RefreshToken, error) {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	for _, t := range f.db.tokens {
		if bytes.Equal(t.TokenHash, hash) {
			return t, nil
		}
	}
	return domain.RefreshToken{}, domain.ErrNotFound
}

func (f fakeTokens) RevokeAll(_ context.Context, customerID int32) error {
	f.db.mu.Lock()
	defer f.db.mu.Unlock()
	now := f.db.clock.Now()
	for i, t := range f.db.tokens {
		if t.CustomerID == customerID && t.RevokedAt == nil {
			f.db.tokens[i].RevokedAt = &now
		}
	}
	return nil
}

type noTx struct{}

func (noTx) WithTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type fixture struct {
	svc   *Service
	db    *fakeDB
	clock *clock
	logs  *bytes.Buffer
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	clk := &clock{t: time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)}
	db := &fakeDB{clock: clk}
	var logs bytes.Buffer
	svc, err := NewService(fakeCustomers{db}, fakeTokens{db}, noTx{}, Options{
		Secret:     testSecret,
		AccessTTL:  testAccessTTL,
		RefreshTTL: testRefreshTTL,
		BcryptCost: bcrypt.MinCost,
		Now:        clk.Now,
	}, slog.New(slog.NewTextHandler(&logs, nil)))
	require.NoError(t, err)
	return fixture{svc: svc, db: db, clock: clk, logs: &logs}
}

func (f fixture) register(t *testing.T, email string) Result {
	t.Helper()
	res, err := f.svc.Register(t.Context(), RegisterInput{FullName: "Иванов Иван", Email: email, Password: testPassword})
	require.NoError(t, err)
	return res
}

func TestRegister(t *testing.T) {
	f := newFixture(t)

	res, err := f.svc.Register(t.Context(), RegisterInput{
		FullName: "  Иванов Иван ",
		Email:    " Ivanov@Mail.RU ",
		Phone:    "+79001112233",
		Password: testPassword,
	})
	require.NoError(t, err)

	c := res.Customer
	assert.Equal(t, int32(1), c.ID)
	assert.Equal(t, "Иванов Иван", c.FullName)
	assert.Equal(t, "ivanov@mail.ru", c.Email, "email хранится в нижнем регистре")
	assert.Equal(t, domain.RoleCustomer, c.Role, "регистрация не даёт роль admin")
	require.NoError(t, bcrypt.CompareHashAndPassword([]byte(c.PasswordHash), []byte(testPassword)))

	p, err := f.svc.Authenticate(res.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, domain.Principal{CustomerID: 1, Role: domain.RoleCustomer}, p)
	assert.Equal(t, f.clock.Now().Add(testAccessTTL), res.AccessExpiresAt)

	require.Len(t, f.db.tokens, 1)
	stored := f.db.tokens[0]
	assert.Equal(t, hashToken(res.RefreshToken), stored.TokenHash)
	assert.NotContains(t, string(stored.TokenHash), res.RefreshToken, "в базе только хеш")
	assert.Equal(t, f.clock.Now().Add(testRefreshTTL), stored.ExpiresAt)
	assert.Equal(t, stored.ExpiresAt, res.RefreshExpiresAt)
	assert.GreaterOrEqual(t, len(res.RefreshToken), 26, "в токене не меньше 128 бит случайности")
}

func TestRegisterErrors(t *testing.T) {
	f := newFixture(t)
	f.register(t, "ivanov@mail.ru")

	_, err := f.svc.Register(t.Context(), RegisterInput{FullName: "Дубль", Email: "IVANOV@mail.ru", Password: testPassword})
	require.ErrorIs(t, err, domain.ErrEmailTaken)

	_, err = f.svc.Register(t.Context(), RegisterInput{FullName: "Длинный", Email: "long@mail.ru", Password: strings.Repeat("я", 37)})
	require.ErrorIs(t, err, domain.ErrInvalidInput, "74 байта не влезают в bcrypt")
}

func TestLogin(t *testing.T) {
	f := newFixture(t)
	registered := f.register(t, "ivanov@mail.ru")

	res, err := f.svc.Login(t.Context(), "IVANOV@mail.ru ", testPassword)
	require.NoError(t, err)
	assert.Equal(t, registered.Customer.ID, res.Customer.ID)
	assert.NotEqual(t, registered.RefreshToken, res.RefreshToken, "у каждого входа свой refresh-токен")
	assert.Len(t, f.db.tokens, 2)

	_, err = f.svc.Login(t.Context(), "ivanov@mail.ru", "wrong password")
	require.ErrorIs(t, err, domain.ErrInvalidCredentials)

	_, err = f.svc.Login(t.Context(), "nobody@mail.ru", testPassword)
	require.ErrorIs(t, err, domain.ErrInvalidCredentials, "неизвестный email неотличим от неверного пароля")
}

func TestRefreshRotation(t *testing.T) {
	f := newFixture(t)
	first := f.register(t, "ivanov@mail.ru")
	ctx := t.Context()

	f.clock.Advance(time.Minute)
	second, err := f.svc.Refresh(ctx, first.RefreshToken)
	require.NoError(t, err)
	assert.NotEqual(t, first.RefreshToken, second.RefreshToken)
	assert.Equal(t, first.Customer.ID, second.Customer.ID)
	assert.Equal(t, f.clock.Now().Add(testAccessTTL), second.AccessExpiresAt)

	t.Run("old token within grace period", func(t *testing.T) {
		f.clock.Advance(reuseGrace / 2)
		_, err := f.svc.Refresh(ctx, first.RefreshToken)
		require.ErrorIs(t, err, domain.ErrUnauthenticated)
		assert.NotContains(t, f.logs.String(), "reused", "гонка двух вкладок — не кража")
	})

	third, err := f.svc.Refresh(ctx, second.RefreshToken)
	require.NoError(t, err, "новый токен продолжает работать")

	t.Run("old token reused later revokes everything", func(t *testing.T) {
		f.clock.Advance(time.Minute)
		_, err := f.svc.Refresh(ctx, first.RefreshToken)
		require.ErrorIs(t, err, domain.ErrUnauthenticated)
		assert.Contains(t, f.logs.String(), "reused")

		_, err = f.svc.Refresh(ctx, third.RefreshToken)
		require.ErrorIs(t, err, domain.ErrUnauthenticated, "токен, выданный последним, тоже отозван")
		for _, tok := range f.db.tokens {
			assert.NotNil(t, tok.RevokedAt)
		}
	})
}

func TestRefreshOnlyRevokesOwnTokens(t *testing.T) {
	f := newFixture(t)
	victim := f.register(t, "ivanov@mail.ru")
	other := f.register(t, "petrova@mail.ru")

	rotated, err := f.svc.Refresh(t.Context(), victim.RefreshToken)
	require.NoError(t, err)
	f.clock.Advance(time.Hour)
	_, err = f.svc.Refresh(t.Context(), victim.RefreshToken)
	require.ErrorIs(t, err, domain.ErrUnauthenticated)

	_, err = f.svc.Refresh(t.Context(), rotated.RefreshToken)
	require.ErrorIs(t, err, domain.ErrUnauthenticated)
	_, err = f.svc.Refresh(t.Context(), other.RefreshToken)
	require.NoError(t, err, "токены другого клиента не тронуты")
}

func TestRefreshRejected(t *testing.T) {
	f := newFixture(t)
	res := f.register(t, "ivanov@mail.ru")

	for _, token := range []string{"", "not-a-token"} {
		_, err := f.svc.Refresh(t.Context(), token)
		require.ErrorIs(t, err, domain.ErrUnauthenticated, token)
	}

	f.clock.Advance(testRefreshTTL)
	_, err := f.svc.Refresh(t.Context(), res.RefreshToken)
	require.ErrorIs(t, err, domain.ErrUnauthenticated, "истёкший токен")
	assert.NotContains(t, f.logs.String(), "reused")
}

func TestRefreshUsesCurrentRole(t *testing.T) {
	f := newFixture(t)
	res := f.register(t, "admin@cinema.local")
	f.db.customers[0].Role = domain.RoleAdmin

	refreshed, err := f.svc.Refresh(t.Context(), res.RefreshToken)
	require.NoError(t, err)
	p, err := f.svc.Authenticate(refreshed.AccessToken)
	require.NoError(t, err)
	assert.Equal(t, domain.RoleAdmin, p.Role)
}

func TestLogout(t *testing.T) {
	f := newFixture(t)
	res := f.register(t, "ivanov@mail.ru")

	require.NoError(t, f.svc.Logout(t.Context(), res.RefreshToken))
	_, err := f.svc.Refresh(t.Context(), res.RefreshToken)
	require.ErrorIs(t, err, domain.ErrUnauthenticated)

	require.NoError(t, f.svc.Logout(t.Context(), res.RefreshToken), "повторный выход")
	require.NoError(t, f.svc.Logout(t.Context(), "unknown"))
	require.NoError(t, f.svc.Logout(t.Context(), ""))
}

func TestAuthenticateExpired(t *testing.T) {
	f := newFixture(t)
	res := f.register(t, "ivanov@mail.ru")

	f.clock.Advance(testAccessTTL + time.Second)
	_, err := f.svc.Authenticate(res.AccessToken)
	require.ErrorIs(t, err, domain.ErrTokenExpired)
}

func TestCustomer(t *testing.T) {
	f := newFixture(t)
	res := f.register(t, "ivanov@mail.ru")

	c, err := f.svc.Customer(t.Context(), res.Customer.ID)
	require.NoError(t, err)
	assert.Equal(t, res.Customer, c)

	_, err = f.svc.Customer(t.Context(), 999)
	require.ErrorIs(t, err, domain.ErrNotFound)
}
