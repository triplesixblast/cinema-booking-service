package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/auth"
)

type fakeAuth struct {
	result auth.Result
	err    error

	registered    *auth.RegisterInput
	loginEmail    string
	refreshCalled bool
	refreshToken  string
	logoutToken   string

	principal domain.Principal
	authErr   error
	customer  domain.Customer
}

func (f *fakeAuth) Register(_ context.Context, in auth.RegisterInput) (auth.Result, error) {
	f.registered = &in
	return f.result, f.err
}

func (f *fakeAuth) Login(_ context.Context, email, _ string) (auth.Result, error) {
	f.loginEmail = email
	return f.result, f.err
}

func (f *fakeAuth) Refresh(_ context.Context, token string) (auth.Result, error) {
	f.refreshCalled = true
	f.refreshToken = token
	return f.result, f.err
}

func (f *fakeAuth) Logout(_ context.Context, token string) error {
	f.logoutToken = token
	return f.err
}

func (f *fakeAuth) Authenticate(token string) (domain.Principal, error) {
	if token != "good-token" {
		if f.authErr != nil {
			return domain.Principal{}, f.authErr
		}
		return domain.Principal{}, domain.ErrUnauthenticated
	}
	return f.principal, nil
}

func (f *fakeAuth) Customer(_ context.Context, id int32) (domain.Customer, error) {
	if id != f.customer.ID {
		return domain.Customer{}, domain.ErrNotFound
	}
	return f.customer, nil
}

var testCustomer = domain.Customer{
	ID:        7,
	FullName:  "Иванов Иван",
	Email:     "ivanov@mail.ru",
	Phone:     "+79001112233",
	Role:      domain.RoleCustomer,
	CreatedAt: time.Date(2026, 11, 9, 20, 3, 12, 0, time.FixedZone("MSK", 3*3600)),
	// хеш не должен попасть в ответ
	PasswordHash: "$2a$10$secret",
}

func newAuthServer(t *testing.T, fake *fakeAuth) *Server {
	t.Helper()
	return NewServer(testConfig(), logging.New(&bytes.Buffer{}, slog.LevelDebug), Deps{Auth: fake})
}

func okResult() auth.Result {
	return auth.Result{
		Customer:         testCustomer,
		AccessToken:      "access-jwt",
		AccessExpiresAt:  time.Now().Add(15 * time.Minute),
		RefreshToken:     "refresh-random",
		RefreshExpiresAt: time.Now().Add(30 * 24 * time.Hour),
	}
}

func postJSON(t *testing.T, s *Server, target, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func refreshCookie(t *testing.T, rec *httptest.ResponseRecorder) *http.Cookie {
	t.Helper()
	for _, c := range rec.Result().Cookies() {
		if c.Name == refreshCookieName {
			return c
		}
	}
	t.Fatalf("no %s cookie in response, Set-Cookie: %v", refreshCookieName, rec.Header().Values("Set-Cookie"))
	return nil
}

func TestRegister(t *testing.T) {
	fake := &fakeAuth{result: okResult()}
	s := newAuthServer(t, fake)

	rec := postJSON(t, s, "/api/v1/auth/register",
		`{"full_name":"Иванов Иван","email":"ivanov@mail.ru","phone":"+79001112233","password":"password1"}`)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	require.NotNil(t, fake.registered)
	assert.Equal(t, auth.RegisterInput{FullName: "Иванов Иван", Email: "ivanov@mail.ru", Phone: "+79001112233", Password: "password1"}, *fake.registered)

	assert.JSONEq(t, `{
		"access_token": "access-jwt",
		"token_type": "Bearer",
		"expires_in": 900,
		"customer": {
			"id": 7,
			"full_name": "Иванов Иван",
			"email": "ivanov@mail.ru",
			"phone": "+79001112233",
			"role": "customer",
			"created_at": "2026-11-09T20:03:12+03:00"
		}
	}`, rec.Body.String())
	assert.NotContains(t, rec.Body.String(), "refresh-random", "refresh-токен только в cookie")
	assert.NotContains(t, rec.Body.String(), "secret")
	assert.Equal(t, "no-store", rec.Header().Get(echo.HeaderCacheControl))

	cookie := refreshCookie(t, rec)
	assert.Equal(t, "refresh-random", cookie.Value)
	assert.True(t, cookie.HttpOnly, "JavaScript не должен видеть refresh-токен")
	assert.True(t, cookie.Secure, "браузеры принимают Secure и на http://localhost")
	assert.Equal(t, http.SameSiteStrictMode, cookie.SameSite)
	assert.Equal(t, "/api/v1/auth", cookie.Path)
	assert.InDelta(t, (30 * 24 * time.Hour).Seconds(), float64(cookie.MaxAge), 5)
}

func TestRegisterValidation(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantFields []string
	}{
		{"empty body", ``, []string{"full_name", "email", "password"}},
		{"empty object", `{}`, []string{"full_name", "email", "password"}},
		{"bad email", `{"full_name":"И","email":"ivanov","password":"password1"}`, []string{"email"}},
		{"short password", `{"full_name":"И","email":"i@mail.ru","password":"1234567"}`, []string{"password"}},
		{"password over 72 bytes", `{"full_name":"И","email":"i@mail.ru","password":"` + strings.Repeat("я", 37) + `"}`, []string{"password"}},
		{"bad phone", `{"full_name":"И","email":"i@mail.ru","password":"password1","phone":"8 900 111"}`, []string{"phone"}},
		{"phone without plus", `{"full_name":"И","email":"i@mail.ru","password":"password1","phone":"89001112233"}`, []string{"phone"}},
		{"long name", `{"full_name":"` + strings.Repeat("я", 151) + `","email":"i@mail.ru","password":"password1"}`, []string{"full_name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeAuth{result: okResult()}
			s := newAuthServer(t, fake)

			rec := postJSON(t, s, "/api/v1/auth/register", tt.body)

			require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
			body := decodeJSON[errorBody](t, rec)
			assert.Equal(t, "validation_failed", body.Error.Code)
			assert.Len(t, body.Error.Fields, len(tt.wantFields), body.Error.Fields)
			for _, f := range tt.wantFields {
				assert.NotEmpty(t, body.Error.Fields[f], f)
			}
			assert.Nil(t, fake.registered, "до сервиса невалидный запрос не доходит")
		})
	}

	t.Run("cyrillic password within 72 bytes", func(t *testing.T) {
		fake := &fakeAuth{result: okResult()}
		s := newAuthServer(t, fake)
		rec := postJSON(t, s, "/api/v1/auth/register",
			`{"full_name":"И","email":"i@mail.ru","password":"`+strings.Repeat("я", 36)+`"}`)
		assert.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	})
}

func TestRegisterBadRequest(t *testing.T) {
	s := newAuthServer(t, &fakeAuth{})

	rec := postJSON(t, s, "/api/v1/auth/register", `{"email":`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Equal(t, "bad_request", decodeJSON[errorBody](t, rec).Error.Code)

	big := `{"full_name":"` + strings.Repeat("a", maxBodyBytes) + `"}`
	rec = postJSON(t, s, "/api/v1/auth/register", big)
	assert.Equal(t, http.StatusRequestEntityTooLarge, rec.Code)
}

func TestRegisterEmailTaken(t *testing.T) {
	s := newAuthServer(t, &fakeAuth{err: fmt.Errorf("register: %w", domain.ErrEmailTaken)})

	rec := postJSON(t, s, "/api/v1/auth/register", `{"full_name":"И","email":"i@mail.ru","password":"password1"}`)

	assert.Equal(t, http.StatusConflict, rec.Code)
	assert.Equal(t, "email_taken", decodeJSON[errorBody](t, rec).Error.Code)
	assert.Empty(t, rec.Header().Values("Set-Cookie"))
}

func TestLogin(t *testing.T) {
	fake := &fakeAuth{result: okResult()}
	s := newAuthServer(t, fake)

	rec := postJSON(t, s, "/api/v1/auth/login", `{"email":"Ivanov@mail.ru","password":"password"}`)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "Ivanov@mail.ru", fake.loginEmail)
	assert.Equal(t, "access-jwt", decodeJSON[tokenResponse](t, rec).AccessToken)
}

func TestLoginInvalidCredentials(t *testing.T) {
	s := newAuthServer(t, &fakeAuth{err: domain.ErrInvalidCredentials})

	rec := postJSON(t, s, "/api/v1/auth/login", `{"email":"i@mail.ru","password":"wrong"}`)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Equal(t, "invalid_credentials", decodeJSON[errorBody](t, rec).Error.Code)
	assert.Equal(t, `Bearer realm="cinema"`, rec.Header().Get(echo.HeaderWWWAuthenticate))
}

func TestRefresh(t *testing.T) {
	fake := &fakeAuth{result: okResult()}
	s := newAuthServer(t, fake)

	rec := postJSON(t, s, "/api/v1/auth/refresh", ``, &http.Cookie{Name: refreshCookieName, Value: "old-refresh"})

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "old-refresh", fake.refreshToken)
	assert.Equal(t, "refresh-random", refreshCookie(t, rec).Value, "в cookie уже новый токен")
}

func TestRefreshRejectedClearsCookie(t *testing.T) {
	fake := &fakeAuth{err: fmt.Errorf("refresh: %w", domain.ErrUnauthenticated)}
	s := newAuthServer(t, fake)

	rec := postJSON(t, s, "/api/v1/auth/refresh", ``)

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.True(t, fake.refreshCalled)
	assert.Empty(t, fake.refreshToken)
	cookie := refreshCookie(t, rec)
	assert.Empty(t, cookie.Value)
	assert.Negative(t, cookie.MaxAge, "браузер удалит cookie")
}

func TestRefreshInternalErrorKeepsCookie(t *testing.T) {
	s := newAuthServer(t, &fakeAuth{err: context.DeadlineExceeded})

	rec := postJSON(t, s, "/api/v1/auth/refresh", ``, &http.Cookie{Name: refreshCookieName, Value: "old-refresh"})

	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Empty(t, rec.Header().Values("Set-Cookie"), "при сбое базы токен не стираем, его можно повторить")
}

func TestLogout(t *testing.T) {
	fake := &fakeAuth{}
	s := newAuthServer(t, fake)

	rec := postJSON(t, s, "/api/v1/auth/logout", ``, &http.Cookie{Name: refreshCookieName, Value: "my-refresh"})

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, "my-refresh", fake.logoutToken)
	assert.Negative(t, refreshCookie(t, rec).MaxAge)
}

func TestMe(t *testing.T) {
	fake := &fakeAuth{
		principal: domain.Principal{CustomerID: testCustomer.ID, Role: domain.RoleCustomer},
		authErr:   domain.ErrTokenExpired,
		customer:  testCustomer,
	}
	s := newAuthServer(t, fake)

	tests := []struct {
		name       string
		header     string
		wantStatus int
		wantCode   string
	}{
		{"no header", "", http.StatusUnauthorized, "unauthorized"},
		{"basic auth", "Basic aXZhbm92OnBhc3N3b3Jk", http.StatusUnauthorized, "unauthorized"},
		{"empty bearer", "Bearer ", http.StatusUnauthorized, "unauthorized"},
		{"expired token", "Bearer expired", http.StatusUnauthorized, "token_expired"},
		{"valid token", "Bearer good-token", http.StatusOK, ""},
		{"lowercase scheme", "bearer good-token", http.StatusOK, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			header := http.Header{}
			if tt.header != "" {
				header.Set(echo.HeaderAuthorization, tt.header)
			}
			rec := do(t, s, http.MethodGet, "/api/v1/me", header)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			if tt.wantCode != "" {
				assert.Equal(t, tt.wantCode, decodeJSON[errorBody](t, rec).Error.Code)
				assert.NotEmpty(t, rec.Header().Get(echo.HeaderWWWAuthenticate))
				return
			}
			assert.JSONEq(t, `{
				"id": 7,
				"full_name": "Иванов Иван",
				"email": "ivanov@mail.ru",
				"phone": "+79001112233",
				"role": "customer",
				"created_at": "2026-11-09T20:03:12+03:00"
			}`, rec.Body.String())
		})
	}
}

func TestRequireRole(t *testing.T) {
	fake := &fakeAuth{}
	s := newAuthServer(t, fake)
	s.echo.GET("/admin-only", func(c *echo.Context) error { return c.NoContent(http.StatusOK) },
		authenticate(fake), requireRole(domain.RoleAdmin))

	call := func(role domain.Role) int {
		fake.principal = domain.Principal{CustomerID: 1, Role: role}
		return do(t, s, http.MethodGet, "/admin-only", http.Header{echo.HeaderAuthorization: {"Bearer good-token"}}).Code
	}
	assert.Equal(t, http.StatusOK, call(domain.RoleAdmin))
	assert.Equal(t, http.StatusForbidden, call(domain.RoleCustomer))
	assert.Equal(t, http.StatusUnauthorized, do(t, s, http.MethodGet, "/admin-only", nil).Code)
}
