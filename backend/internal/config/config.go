package config

import (
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/go-playground/validator/v10"
)

type Config struct {
	Env      string     `env:"APP_ENV"      envDefault:"dev"           validate:"oneof=dev prod"`
	LogLevel slog.Level `env:"LOG_LEVEL"    envDefault:"info"`
	TimeZone string     `env:"APP_TIMEZONE" envDefault:"Europe/Moscow" validate:"required"`

	MigrateOnStart bool `env:"MIGRATE_ON_START" envDefault:"false"`
	SeedOnStart    bool `env:"SEED_ON_START"    envDefault:"false"`

	HTTP     HTTP     `envPrefix:"HTTP_"`
	Postgres Postgres `envPrefix:"PG_"`
	Redis    Redis    `envPrefix:"REDIS_"`
	Auth     Auth     `envPrefix:"AUTH_"`
	Booking  Booking  `envPrefix:"BOOKING_"`
	Worker   Worker   `envPrefix:"WORKER_"`

	Location *time.Location `env:"-" validate:"-"`
}

type HTTP struct {
	Addr              string        `env:"ADDR"                envDefault:":8080" validate:"required"`
	ReadHeaderTimeout time.Duration `env:"READ_HEADER_TIMEOUT" envDefault:"5s"    validate:"gt=0"`
	ReadTimeout       time.Duration `env:"READ_TIMEOUT"        envDefault:"15s"   validate:"gt=0"`
	IdleTimeout       time.Duration `env:"IDLE_TIMEOUT"        envDefault:"60s"   validate:"gt=0"`
	RequestTimeout    time.Duration `env:"REQUEST_TIMEOUT"     envDefault:"10s"   validate:"gt=0"`
	ShutdownTimeout   time.Duration `env:"SHUTDOWN_TIMEOUT"    envDefault:"15s"   validate:"gt=0"`
	SSEHeartbeat      time.Duration `env:"SSE_HEARTBEAT"       envDefault:"15s"   validate:"gt=0"`
	CORSOrigins       []string      `env:"CORS_ORIGINS" envSeparator:"," validate:"dive,url"`
}

type Postgres struct {
	DSN      string `env:"DSN,required" validate:"required"`
	MaxConns int32  `env:"MAX_CONNS"    envDefault:"10" validate:"gte=1,lte=200"`
}

type Redis struct {
	Addr     string        `env:"ADDR"     envDefault:"localhost:6379" validate:"required,hostname_port"`
	Password string        `env:"PASSWORD"`
	DB       int           `env:"DB"       envDefault:"0"              validate:"gte=0,lte=15"`
	Timeout  time.Duration `env:"TIMEOUT"  envDefault:"2s"             validate:"gt=0"`
}

type Auth struct {
	JWTSecret  string        `env:"JWT_SECRET,required" validate:"min=32"`
	AccessTTL  time.Duration `env:"ACCESS_TTL"          envDefault:"15m"  validate:"gt=0"`
	RefreshTTL time.Duration `env:"REFRESH_TTL"         envDefault:"720h" validate:"gtfield=AccessTTL"`
}

type Booking struct {
	LockTTL   time.Duration `env:"LOCK_TTL"   envDefault:"10m" validate:"min=1s"`
	LockLimit int64         `env:"LOCK_LIMIT" envDefault:"5"   validate:"min=1"`
}

type Worker struct {
	SoldSyncInterval       time.Duration `env:"SOLD_SYNC_INTERVAL"       envDefault:"5m"  validate:"min=1s"`
	RevenueRefreshInterval time.Duration `env:"REVENUE_REFRESH_INTERVAL" envDefault:"10m" validate:"min=1s"`
}

func Load() (Config, error) {
	return parse(env.Options{})
}

func parse(opts env.Options) (Config, error) {
	cfg, err := env.ParseAsWithOptions[Config](opts)
	if err != nil {
		return Config{}, fmt.Errorf("parse env: %w", err)
	}
	if err := validator.New(validator.WithRequiredStructEnabled()).Struct(cfg); err != nil {
		return Config{}, fmt.Errorf("validate config: %w", err)
	}
	// у тестовых учётных записей, включая главного администратора, один известный пароль
	if cfg.SeedOnStart && cfg.Env != "dev" {
		return Config{}, errors.New("validate config: SEED_ON_START is allowed only with APP_ENV=dev")
	}
	if slices.Contains(cfg.HTTP.CORSOrigins, "*") {
		return Config{}, errors.New("validate config: HTTP_CORS_ORIGINS must list explicit origins, credentials are not allowed with *")
	}
	loc, err := time.LoadLocation(cfg.TimeZone)
	if err != nil {
		return Config{}, fmt.Errorf("validate config: APP_TIMEZONE: %w", err)
	}
	cfg.Location = loc
	return cfg, nil
}
