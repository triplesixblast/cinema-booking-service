package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

// токен, отозванный ротацией меньше reuseGrace назад, предъявили почти одновременно
// с новым: так бывает, когда две вкладки обновляют токен разом. это не кража,
// поэтому остальные сессии клиента не отзываются
const reuseGrace = 10 * time.Second

type CustomerRepository interface {
	Create(ctx context.Context, c domain.Customer) (domain.Customer, error)
	ByID(ctx context.Context, id int32) (domain.Customer, error)
	ByEmail(ctx context.Context, email string) (domain.Customer, error)
}

type RefreshTokenRepository interface {
	Create(ctx context.Context, t domain.RefreshToken) error
	RevokeActive(ctx context.Context, hash []byte) (int32, error)
	ByHash(ctx context.Context, hash []byte) (domain.RefreshToken, error)
	RevokeAll(ctx context.Context, customerID int32) error
}

type Transactor interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
}

type Options struct {
	Secret     []byte
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	BcryptCost int              // 0 — bcrypt.DefaultCost
	Now        func() time.Time // nil — time.Now
}

type RegisterInput struct {
	FullName string
	Email    string
	Phone    string
	Password string
}

// Result — клиент и выданная ему пара токенов
type Result struct {
	Customer         domain.Customer
	AccessToken      string
	AccessExpiresAt  time.Time
	RefreshToken     string
	RefreshExpiresAt time.Time
}

type Service struct {
	customers  CustomerRepository
	tokens     RefreshTokenRepository
	tx         Transactor
	access     accessTokens
	refreshTTL time.Duration
	bcryptCost int
	// хеш для сравнения, когда email не найден: ответ занимает столько же времени,
	// и по задержке нельзя понять, зарегистрирован ли email
	dummyHash []byte
	now       func() time.Time
	log       *slog.Logger
}

func NewService(customers CustomerRepository, tokens RefreshTokenRepository, tx Transactor,
	opts Options, log *slog.Logger,
) (*Service, error) {
	if opts.BcryptCost == 0 {
		opts.BcryptCost = bcrypt.DefaultCost
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	dummyHash, err := bcrypt.GenerateFromPassword([]byte("dummy password"), opts.BcryptCost)
	if err != nil {
		return nil, fmt.Errorf("prepare dummy password hash: %w", err)
	}
	return &Service{
		customers:  customers,
		tokens:     tokens,
		tx:         tx,
		access:     accessTokens{secret: opts.Secret, ttl: opts.AccessTTL, now: opts.Now},
		refreshTTL: opts.RefreshTTL,
		bcryptCost: opts.BcryptCost,
		dummyHash:  dummyHash,
		now:        opts.Now,
		log:        log,
	}, nil
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (Result, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), s.bcryptCost)
	if errors.Is(err, bcrypt.ErrPasswordTooLong) {
		return Result{}, fmt.Errorf("%w: password is longer than 72 bytes", domain.ErrInvalidInput)
	}
	if err != nil {
		return Result{}, fmt.Errorf("hash password: %w", err)
	}

	var res Result
	err = s.tx.WithTx(ctx, func(ctx context.Context) error {
		c, err := s.customers.Create(ctx, domain.Customer{
			FullName:     strings.TrimSpace(in.FullName),
			Email:        normalizeEmail(in.Email),
			Phone:        in.Phone,
			PasswordHash: string(hash),
			Role:         domain.RoleCustomer,
		})
		if err != nil {
			return err
		}
		res, err = s.issue(ctx, c)
		return err
	})
	if err != nil {
		return Result{}, fmt.Errorf("register: %w", err)
	}
	return res, nil
}

func (s *Service) Login(ctx context.Context, email, password string) (Result, error) {
	c, err := s.customers.ByEmail(ctx, normalizeEmail(email))
	if errors.Is(err, domain.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(password))
		return Result{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return Result{}, fmt.Errorf("login: %w", err)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(c.PasswordHash), []byte(password)); err != nil {
		return Result{}, domain.ErrInvalidCredentials
	}

	res, err := s.issue(ctx, c)
	if err != nil {
		return Result{}, fmt.Errorf("login: %w", err)
	}
	return res, nil
}

// Refresh меняет refresh-токен на новую пару токенов, старый отзывается (ротация).
// если предъявлен уже отозванный токен, его, скорее всего, украли: отзываются все
// токены клиента, и войти заново придётся и ему, и тому, кто украл
func (s *Service) Refresh(ctx context.Context, refreshToken string) (Result, error) {
	if refreshToken == "" {
		return Result{}, fmt.Errorf("%w: no refresh token", domain.ErrUnauthenticated)
	}
	hash := hashToken(refreshToken)

	var (
		res     Result
		rotated bool
	)
	err := s.tx.WithTx(ctx, func(ctx context.Context) error {
		customerID, err := s.tokens.RevokeActive(ctx, hash)
		if errors.Is(err, domain.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		rotated = true

		c, err := s.customers.ByID(ctx, customerID)
		if err != nil {
			return err
		}
		res, err = s.issue(ctx, c)
		return err
	})
	if err != nil {
		return Result{}, fmt.Errorf("refresh: %w", err)
	}
	if !rotated {
		return Result{}, s.rejectRefresh(ctx, hash)
	}
	return res, nil
}

// rejectRefresh объясняет, почему токен не подошёл, и при краже отзывает все токены клиента
func (s *Service) rejectRefresh(ctx context.Context, hash []byte) error {
	t, err := s.tokens.ByHash(ctx, hash)
	if errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("%w: unknown refresh token", domain.ErrUnauthenticated)
	}
	if err != nil {
		return fmt.Errorf("refresh: %w", err)
	}
	if t.RevokedAt == nil {
		return fmt.Errorf("%w: refresh token expired", domain.ErrUnauthenticated)
	}
	if s.now().Sub(*t.RevokedAt) <= reuseGrace {
		return fmt.Errorf("%w: refresh token was just rotated", domain.ErrUnauthenticated)
	}

	if err := s.tokens.RevokeAll(ctx, t.CustomerID); err != nil {
		return fmt.Errorf("refresh: %w", err)
	}
	s.log.WarnContext(ctx, "revoked refresh token reused, all customer tokens revoked",
		slog.Int("customer_id", int(t.CustomerID)))
	return fmt.Errorf("%w: revoked refresh token reused", domain.ErrUnauthenticated)
}

// Logout отзывает refresh-токен. неизвестный или уже отозванный токен — не ошибка
func (s *Service) Logout(ctx context.Context, refreshToken string) error {
	if refreshToken == "" {
		return nil
	}
	_, err := s.tokens.RevokeActive(ctx, hashToken(refreshToken))
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return fmt.Errorf("logout: %w", err)
	}
	return nil
}

// Authenticate проверяет access-токен. в базу не ходит, поэтому дёшев для каждого запроса
func (s *Service) Authenticate(accessToken string) (domain.Principal, error) {
	return s.access.parse(accessToken)
}

func (s *Service) Customer(ctx context.Context, id int32) (domain.Customer, error) {
	c, err := s.customers.ByID(ctx, id)
	if err != nil {
		return domain.Customer{}, fmt.Errorf("get customer: %w", err)
	}
	return c, nil
}

func (s *Service) issue(ctx context.Context, c domain.Customer) (Result, error) {
	access, accessExpires, err := s.access.issue(c.ID, c.Role)
	if err != nil {
		return Result{}, err
	}

	refresh := rand.Text()
	refreshExpires := s.now().Add(s.refreshTTL)
	err = s.tokens.Create(ctx, domain.RefreshToken{
		CustomerID: c.ID,
		TokenHash:  hashToken(refresh),
		ExpiresAt:  refreshExpires,
	})
	if err != nil {
		return Result{}, err
	}

	return Result{
		Customer:         c,
		AccessToken:      access,
		AccessExpiresAt:  accessExpires,
		RefreshToken:     refresh,
		RefreshExpiresAt: refreshExpires,
	}, nil
}

// в базе лежит только sha256 токена: утечка таблицы не даёт войти от чужого имени.
// bcrypt тут не нужен, токен случайный и длинный, перебирать его бесполезно
func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
