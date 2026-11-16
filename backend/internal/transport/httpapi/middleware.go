package httpapi

import (
	"crypto/rand"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
)

const (
	headerIdempotencyKey = "Idempotency-Key"
	maxHeaderTokenLen    = 64
	corsMaxAgeSeconds    = 600
)

// requestID берёт id из заголовка X-Request-Id или создаёт новый,
// отдаёт его в ответе и кладёт в контекст для логов
func requestID() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			req := c.Request()
			id := req.Header.Get(echo.HeaderXRequestID)
			if !validHeaderToken(id) {
				id = rand.Text()
			}
			c.Response().Header().Set(echo.HeaderXRequestID, id)
			c.SetRequest(req.WithContext(logging.WithRequestID(req.Context(), id)))
			return next(c)
		}
	}
}

// validHeaderToken проверяет X-Request-Id и Idempotency-Key
func validHeaderToken(id string) bool {
	if id == "" || len(id) > maxHeaderTokenLen {
		return false
	}
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
		default:
			return false
		}
	}
	return true
}

// accessLog пишет одну запись лога на каждый запрос. ошибку сначала обрабатывает
// errorHandler, чтобы в лог попал тот статус, который ушёл клиенту
func accessLog(log *slog.Logger) echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		Skipper: func(c *echo.Context) bool {
			p := c.Request().URL.Path
			return p == "/healthz" || p == "/readyz"
		},
		HandleError:     true,
		LogMethod:       true,
		LogURI:          true,
		LogRoutePath:    true,
		LogStatus:       true,
		LogLatency:      true,
		LogRemoteIP:     true,
		LogUserAgent:    true,
		LogResponseSize: true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			level := slog.LevelInfo
			if v.Status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
			log.LogAttrs(c.Request().Context(), level, "http request",
				slog.String("method", v.Method),
				slog.String("uri", v.URI),
				slog.String("route", v.RoutePath),
				slog.Int("status", v.Status),
				slog.Float64("latency_ms", float64(v.Latency.Microseconds())/1000),
				slog.String("remote_ip", v.RemoteIP),
				slog.String("user_agent", v.UserAgent),
				slog.Int64("bytes_out", v.ResponseSize),
			)
			return nil
		},
	})
}

// cors разрешает запросы из браузера с указанных сайтов. куки разрешены,
// потому что refresh-токен лежит в httpOnly cookie.
func cors(origins []string) echo.MiddlewareFunc {
	return middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:     origins,
		AllowCredentials: true,
		AllowHeaders: []string{
			echo.HeaderAuthorization,
			echo.HeaderContentType,
			echo.HeaderXRequestID,
			headerIdempotencyKey,
		},
		ExposeHeaders: []string{echo.HeaderXRequestID},
		MaxAge:        corsMaxAgeSeconds,
	})
}
