package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/config"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/metrics"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/auth"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/booking"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/catalog"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/live"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/redis"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/transport/httpapi"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/worker"
)

const connectTimeout = 10 * time.Second

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "cinema server: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, postgres.PoolOptions{
		DSN:            cfg.Postgres.DSN,
		MaxConns:       cfg.Postgres.MaxConns,
		Location:       cfg.Location,
		ConnectTimeout: connectTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	if cfg.MigrateOnStart {
		if err := migrate(ctx, pool, log); err != nil {
			return err
		}
	}
	if cfg.SeedOnStart {
		if err := postgres.Seed(ctx, pool, log); err != nil {
			return err
		}
	}

	rdb, err := redis.NewClient(ctx, redis.ClientOptions{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
		Timeout:  cfg.Redis.Timeout,
	})
	if err != nil {
		return err
	}
	defer func() {
		if err := rdb.Close(); err != nil {
			log.Warn("close redis client", slog.Any("error", err))
		}
	}()

	m := metrics.New()
	db := postgres.NewDB(pool)
	customers := postgres.NewCustomers(db)
	sessions := postgres.NewSessions(db)
	seats := postgres.NewSeats(db)
	sold := redis.NewSoldSeats(rdb)
	top := redis.NewTopMovies(rdb)
	authService, err := auth.NewService(customers, postgres.NewRefreshTokens(db), db, auth.Options{
		Secret:     []byte(cfg.Auth.JWTSecret),
		AccessTTL:  cfg.Auth.AccessTTL,
		RefreshTTL: cfg.Auth.RefreshTTL,
	}, log)
	if err != nil {
		return err
	}
	catalogService := catalog.NewService(catalog.Deps{
		Movies:    postgres.NewMovies(db),
		Genres:    postgres.NewGenres(db),
		Halls:     postgres.NewHalls(db),
		Customers: customers,
		Sessions:  sessions,
		Cache:     redis.NewSessionCache(rdb, cfg.Location),
		Top:       top,
		Metrics:   m,
		Location:  cfg.Location,
		Log:       log,
	})
	bookingService := booking.NewService(booking.Deps{
		Sessions:    catalogService,
		Seats:       seats,
		Orders:      postgres.NewOrders(db),
		Locks:       redis.NewSeatLocks(rdb),
		Sold:        sold,
		Limiter:     redis.NewRateLimiter(rdb),
		Events:      redis.NewSeatEvents(rdb),
		Idempotency: redis.NewIdempotency(rdb),
		Top:         top,
		Metrics:     m,
		LockTTL:     cfg.Booking.LockTTL,
		LockLimit:   cfg.Booking.LockLimit,
		Location:    cfg.Location,
		Log:         log,
	})

	hub := live.NewHub(log)
	m.SSEClients(hub.Clients)

	srv := httpapi.NewServer(httpapi.Config{
		Addr:              cfg.HTTP.Addr,
		ReadHeaderTimeout: cfg.HTTP.ReadHeaderTimeout,
		ReadTimeout:       cfg.HTTP.ReadTimeout,
		IdleTimeout:       cfg.HTTP.IdleTimeout,
		RequestTimeout:    cfg.HTTP.RequestTimeout,
		ShutdownTimeout:   cfg.HTTP.ShutdownTimeout,
		SSEHeartbeat:      cfg.HTTP.SSEHeartbeat,
		CORSOrigins:       cfg.HTTP.CORSOrigins,
	}, log, httpapi.Deps{
		Checks: map[string]httpapi.Check{
			"postgres": pool.Ping,
			"redis":    func(ctx context.Context) error { return rdb.Ping(ctx).Err() },
		},
		Auth:     authService,
		Catalog:  catalogService,
		Sessions: catalogService,
		Booking:  bookingService,
		Orders:   bookingService,
		Feed:     hub,
		Reports:  postgres.NewReports(db),
		Metrics:  m,
	})

	log.Info("starting cinema server", slog.String("env", cfg.Env), slog.String("timezone", cfg.TimeZone))
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error { return srv.Run(gctx) })
	g.Go(func() error { return redis.NewSeatEventListener(rdb, log).Listen(gctx, hub.Dispatch) })
	g.Go(func() error { return redis.NewLockExpiry(rdb, log).Listen(gctx) })
	g.Go(func() error {
		soldSync := worker.NewSoldSync(sessions, seats, sold, log)
		worker.Every(gctx, log, "sold sync", cfg.Worker.SoldSyncInterval, soldSync.Run)
		return nil
	})
	g.Go(func() error {
		revenue := postgres.NewMovieRevenue(db)
		worker.Every(gctx, log, "movie revenue refresh", cfg.Worker.RevenueRefreshInterval, func(ctx context.Context) error {
			_, err := revenue.Refresh(ctx)
			return err
		})
		return nil
	})
	if err := g.Wait(); err != nil {
		return err
	}
	log.Info("cinema server stopped")
	return nil
}

func migrate(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	migrator, err := postgres.NewMigrator(pool, log)
	if err != nil {
		return err
	}
	defer migrator.Close()
	return migrator.Up(ctx)
}
