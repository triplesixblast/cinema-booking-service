package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/labstack/echo/v5"
)

const readinessTimeout = 2 * time.Second

// Checker проверяет, доступна ли зависимость
type Checker interface {
	Check(ctx context.Context) error
}

// CheckFunc позволяет передать обычную функцию как Checker
type CheckFunc func(ctx context.Context) error

// Check вызывает f(ctx).
func (f CheckFunc) Check(ctx context.Context) error { return f(ctx) }

const (
	statusOK          = "ok"
	statusFail        = "fail"
	statusUnavailable = "unavailable"
	statusDraining    = "draining"
)

type healthResponse struct {
	Status string            `json:"status"`
	Checks map[string]string `json:"checks,omitempty"`
}

// healthz — проверка, что процесс жив и отвечает
func (s *Server) healthz(c *echo.Context) error {
	return c.JSON(http.StatusOK, healthResponse{Status: statusOK})
}

// readyz — проверка готовности: все зависимости отвечают и сервер не останавливается
func (s *Server) readyz(c *echo.Context) error {
	if s.draining.Load() {
		return c.JSON(http.StatusServiceUnavailable, healthResponse{Status: statusDraining})
	}

	ctx, cancel := context.WithTimeout(c.Request().Context(), readinessTimeout)
	defer cancel()

	var (
		mu      sync.Mutex
		wg      sync.WaitGroup
		results = make(map[string]string, len(s.checks))
		healthy = true
	)
	for name, check := range s.checks {
		wg.Go(func() {
			err := check.Check(ctx)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				healthy = false
				results[name] = statusFail
				s.log.WarnContext(ctx, "readiness check failed", slog.String("check", name), slog.Any("error", err))
				return
			}
			results[name] = statusOK
		})
	}
	wg.Wait()

	if !healthy {
		return c.JSON(http.StatusServiceUnavailable, healthResponse{Status: statusUnavailable, Checks: results})
	}
	return c.JSON(http.StatusOK, healthResponse{Status: statusOK, Checks: results})
}
