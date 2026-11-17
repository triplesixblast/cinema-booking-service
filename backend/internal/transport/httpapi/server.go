package httpapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	apiPrefix    = "/api/v1"
	metricsPath  = "/metrics"
	maxBodyBytes = 1 << 20
)

type Config struct {
	Addr              string
	ReadHeaderTimeout time.Duration
	ReadTimeout       time.Duration
	IdleTimeout       time.Duration
	RequestTimeout    time.Duration
	ShutdownTimeout   time.Duration
	SSEHeartbeat      time.Duration
	CORSOrigins       []string
}

type Deps struct {
	Checks   map[string]Checker
	Auth     AuthService
	Catalog  CatalogService
	Sessions SessionService
	Booking  BookingService
	Orders   OrderService
	Feed     SeatFeed
	Reports  ReportService
	Metrics  Metrics // nil — без метрик и /metrics
}

type Server struct {
	cfg      Config
	log      *slog.Logger
	echo     *echo.Echo
	srv      *http.Server
	checks   map[string]Checker
	draining atomic.Bool
	streams  chan struct{} // закрывается при остановке и завершает потоки SSE
}

func NewServer(cfg Config, log *slog.Logger, deps Deps) *Server {
	e := echo.New()
	e.Logger = log
	e.HTTPErrorHandler = errorHandler(log)
	e.Validator = newValidator()

	s := &Server{
		cfg:     cfg,
		log:     log,
		echo:    e,
		checks:  deps.Checks,
		streams: make(chan struct{}),
	}

	e.Use(requestID())
	if deps.Metrics != nil {
		e.Use(observe(deps.Metrics))
	}
	e.Use(accessLog(log), middleware.Recover())
	if len(cfg.CORSOrigins) > 0 {
		e.Use(cors(cfg.CORSOrigins))
	}
	e.Use(middleware.ContextTimeoutWithConfig(middleware.ContextTimeoutConfig{
		Timeout: cfg.RequestTimeout,
		Skipper: func(c *echo.Context) bool { return c.Path() == apiPrefix+seatEventsPath },
	}))

	e.GET("/healthz", s.healthz)
	e.GET("/readyz", s.readyz)
	if deps.Metrics != nil {
		e.GET(metricsPath, echo.WrapHandler(deps.Metrics.Handler()))
	}
	e.GET(docsPath, docs)
	e.GET(docsPath+"/openapi.yaml", spec)

	api := e.Group(apiPrefix, middleware.BodyLimit(maxBodyBytes))
	ah := &authHandler{auth: deps.Auth}
	api.POST("/auth/register", ah.register)
	api.POST("/auth/login", ah.login)
	api.POST("/auth/refresh", ah.refresh)
	api.POST("/auth/logout", ah.logout)
	api.GET("/me", ah.me, authenticate(deps.Auth))

	admin := []echo.MiddlewareFunc{authenticate(deps.Auth), requireRole(domain.RoleAdmin)}
	ch := &catalogHandler{catalog: deps.Catalog}
	ch.routes(api, admin...)
	sh := &sessionHandler{sessions: deps.Sessions}
	sh.routes(api, admin...)
	bh := &bookingHandler{booking: deps.Booking}
	bh.routes(api, identify(deps.Auth), authenticate(deps.Auth))
	lh := &liveHandler{sessions: deps.Sessions, feed: deps.Feed, heartbeat: cfg.SSEHeartbeat, stop: s.streams}
	lh.routes(api)
	oh := &orderHandler{orders: deps.Orders}
	oh.routes(api, authenticate(deps.Auth))
	rh := &reportHandler{reports: deps.Reports}
	rh.routes(api, admin...)

	s.srv = &http.Server{
		Addr:              cfg.Addr,
		Handler:           e,
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		ReadTimeout:       cfg.ReadTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelError),
	}
	return s
}

// Handler возвращает корневой обработчик.
func (s *Server) Handler() http.Handler { return s.echo }

func (s *Server) Run(ctx context.Context) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen %s: %w", s.cfg.Addr, err)
	}
	return s.Serve(ctx, ln)
}

func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	errCh := make(chan error, 1)
	go func() { errCh <- s.srv.Serve(ln) }()
	s.log.InfoContext(ctx, "http server started", slog.String("addr", ln.Addr().String()))

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("serve http: %w", err)
	case <-ctx.Done():
	}

	s.draining.Store(true)
	s.log.InfoContext(ctx, "http server shutting down", slog.String("timeout", s.cfg.ShutdownTimeout.String()))
	// Shutdown ждёт, пока запросы закончатся, а поток SSE сам не заканчивается
	close(s.streams)

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.cfg.ShutdownTimeout)
	defer cancel()
	if err := s.srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}
	if err := <-errCh; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve http: %w", err)
	}
	s.log.InfoContext(ctx, "http server stopped")
	return nil
}
