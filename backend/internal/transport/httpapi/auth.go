package httpapi

import (
	"context"
	"errors"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/auth"
)

const (
	refreshCookieName = "refresh_token"
	// cookie уходит только на /auth/refresh и /auth/logout, остальным запросам она не нужна
	refreshCookiePath = apiPrefix + "/auth"
	principalKey      = "principal"
)

type AuthService interface {
	Register(ctx context.Context, in auth.RegisterInput) (auth.Result, error)
	Login(ctx context.Context, email, password string) (auth.Result, error)
	Refresh(ctx context.Context, refreshToken string) (auth.Result, error)
	Logout(ctx context.Context, refreshToken string) error
	Authenticate(accessToken string) (domain.Principal, error)
	Customer(ctx context.Context, id int32) (domain.Customer, error)
}

type registerRequest struct {
	FullName string `json:"full_name" validate:"required,max=150"`
	Email    string `json:"email"     validate:"required,email,max=150"`
	Phone    string `json:"phone"     validate:"omitempty,phone"`
	Password string `json:"password"  validate:"required,min=8,maxbytes=72"`
}

type loginRequest struct {
	Email    string `json:"email"    validate:"required"`
	Password string `json:"password" validate:"required"`
}

type tokenResponse struct {
	AccessToken string           `json:"access_token"`
	TokenType   string           `json:"token_type"`
	ExpiresIn   int              `json:"expires_in"`
	Customer    customerResponse `json:"customer"`
}

type customerResponse struct {
	ID        int32       `json:"id"`
	FullName  string      `json:"full_name"`
	Email     string      `json:"email"`
	Phone     string      `json:"phone,omitempty"`
	Role      domain.Role `json:"role"`
	CreatedAt time.Time   `json:"created_at"`
}

func toCustomerResponse(c domain.Customer) customerResponse {
	return customerResponse{
		ID:        c.ID,
		FullName:  c.FullName,
		Email:     c.Email,
		Phone:     c.Phone,
		Role:      c.Role,
		CreatedAt: c.CreatedAt,
	}
}

type authHandler struct {
	auth AuthService
}

func (h *authHandler) register(c *echo.Context) error {
	var req registerRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.auth.Register(c.Request().Context(), auth.RegisterInput{
		FullName: req.FullName,
		Email:    req.Email,
		Phone:    req.Phone,
		Password: req.Password,
	})
	if err != nil {
		return err
	}
	return h.respondWithTokens(c, http.StatusCreated, res)
}

func (h *authHandler) login(c *echo.Context) error {
	var req loginRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	res, err := h.auth.Login(c.Request().Context(), req.Email, req.Password)
	if err != nil {
		return err
	}
	return h.respondWithTokens(c, http.StatusOK, res)
}

func (h *authHandler) refresh(c *echo.Context) error {
	res, err := h.auth.Refresh(c.Request().Context(), h.refreshToken(c))
	if errors.Is(err, domain.ErrUnauthenticated) {
		h.clearRefreshCookie(c)
	}
	if err != nil {
		return err
	}
	return h.respondWithTokens(c, http.StatusOK, res)
}

func (h *authHandler) logout(c *echo.Context) error {
	if err := h.auth.Logout(c.Request().Context(), h.refreshToken(c)); err != nil {
		return err
	}
	h.clearRefreshCookie(c)
	return c.NoContent(http.StatusNoContent)
}

func (h *authHandler) me(c *echo.Context, p domain.Principal) error {
	customer, err := h.auth.Customer(c.Request().Context(), p.CustomerID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toCustomerResponse(customer))
}

func (h *authHandler) respondWithTokens(c *echo.Context, status int, res auth.Result) error {
	c.SetCookie(newRefreshCookie(res.RefreshToken, res.RefreshExpiresAt, int(time.Until(res.RefreshExpiresAt).Seconds())))
	c.Response().Header().Set(echo.HeaderCacheControl, "no-store")
	return c.JSON(status, tokenResponse{
		AccessToken: res.AccessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int(math.Round(time.Until(res.AccessExpiresAt).Seconds())),
		Customer:    toCustomerResponse(res.Customer),
	})
}

func (h *authHandler) clearRefreshCookie(c *echo.Context) {
	c.SetCookie(newRefreshCookie("", time.Time{}, -1))
}

// newRefreshCookie с maxAge -1 удаляет cookie в браузере
func newRefreshCookie(value string, expires time.Time, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     refreshCookieName,
		Value:    value,
		Path:     refreshCookiePath,
		Expires:  expires,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
	}
}

func (h *authHandler) refreshToken(c *echo.Context) string {
	cookie, err := c.Cookie(refreshCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// authenticate пропускает запрос только с действующим access-токеном в заголовке
// Authorization: Bearer <токен> и кладёт в контекст, кто его выполняет
func authenticate(svc AuthService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			scheme, token, ok := strings.Cut(c.Request().Header.Get(echo.HeaderAuthorization), " ")
			if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
				return domain.ErrUnauthenticated
			}
			p, err := svc.Authenticate(token)
			if err != nil {
				return err
			}
			c.Set(principalKey, p)
			return next(c)
		}
	}
}

// identify пускает гостей, но переданный токен должен быть действующим
func identify(svc AuthService) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		withToken := authenticate(svc)(next)
		return func(c *echo.Context) error {
			if c.Request().Header.Get(echo.HeaderAuthorization) == "" {
				return next(c)
			}
			return withToken(c)
		}
	}
}

// requireRole ставится после authenticate и пропускает только указанные роли
func requireRole(roles ...domain.Role) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			p, ok := principalFrom(c)
			if !ok {
				return domain.ErrUnauthenticated
			}
			if !slices.Contains(roles, p.Role) {
				return domain.ErrForbidden
			}
			return next(c)
		}
	}
}

func principalFrom(c *echo.Context) (domain.Principal, bool) {
	p, ok := c.Get(principalKey).(domain.Principal)
	return p, ok
}

// withPrincipal ставится на маршрут за authenticate и передаёт обработчику, кто выполняет запрос
func withPrincipal(h func(c *echo.Context, p domain.Principal) error) echo.HandlerFunc {
	return func(c *echo.Context) error {
		p, ok := principalFrom(c)
		if !ok {
			return domain.ErrUnauthenticated
		}
		return h(c, p)
	}
}
