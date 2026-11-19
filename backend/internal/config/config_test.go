package config

import (
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testDSN    = "postgres://cinema:cinema@localhost:5432/cinema?sslmode=disable"
	testSecret = "test-secret-test-secret-test-secret"
)

// validVars — минимальный рабочий набор переменных с подменой отдельных значений
func validVars(overrides map[string]string) map[string]string {
	vars := map[string]string{"PG_DSN": testDSN, "AUTH_JWT_SECRET": testSecret}
	maps.Copy(vars, overrides)
	return vars
}

func parseFrom(vars map[string]string) (Config, error) {
	return parse(env.Options{Environment: vars})
}

func TestParseDefaults(t *testing.T) {
	cfg, err := parseFrom(validVars(nil))
	require.NoError(t, err)

	assert.Equal(t, "dev", cfg.Env)
	assert.Equal(t, slog.LevelInfo, cfg.LogLevel)
	assert.False(t, cfg.MigrateOnStart)
	assert.False(t, cfg.SeedOnStart)
	assert.Equal(t, ":8080", cfg.HTTP.Addr)
	assert.Equal(t, 10*time.Second, cfg.HTTP.RequestTimeout)
	assert.Empty(t, cfg.HTTP.CORSOrigins)
	assert.Equal(t, int32(10), cfg.Postgres.MaxConns)
	assert.Equal(t, "localhost:6379", cfg.Redis.Addr)
	require.NotNil(t, cfg.Location)
	assert.Equal(t, "Europe/Moscow", cfg.Location.String())
	assert.Equal(t, testSecret, cfg.Auth.JWTSecret)
	assert.Equal(t, 15*time.Minute, cfg.Auth.AccessTTL)
	assert.Equal(t, 30*24*time.Hour, cfg.Auth.RefreshTTL)
	assert.Equal(t, 10*time.Minute, cfg.Booking.LockTTL)
	assert.Equal(t, int64(5), cfg.Booking.LockLimit)
	assert.Equal(t, 5*time.Minute, cfg.Worker.SoldSyncInterval)
	assert.Equal(t, 10*time.Minute, cfg.Worker.RevenueRefreshInterval)
}

func TestParseOverrides(t *testing.T) {
	cfg, err := parseFrom(validVars(map[string]string{
		"APP_ENV":           "prod",
		"LOG_LEVEL":         "debug",
		"MIGRATE_ON_START":  "true",
		"PG_DSN":            testDSN,
		"PG_MAX_CONNS":      "25",
		"HTTP_CORS_ORIGINS": "http://localhost:5173,http://localhost:3000",
		"REDIS_TIMEOUT":     "500ms",
		"AUTH_ACCESS_TTL":   "5m",
		"AUTH_REFRESH_TTL":  "24h",
		"BOOKING_LOCK_TTL":  "30s",
	}))
	require.NoError(t, err)

	assert.Equal(t, "prod", cfg.Env)
	assert.Equal(t, slog.LevelDebug, cfg.LogLevel)
	assert.True(t, cfg.MigrateOnStart)
	assert.Equal(t, int32(25), cfg.Postgres.MaxConns)
	assert.Equal(t, []string{"http://localhost:5173", "http://localhost:3000"}, cfg.HTTP.CORSOrigins)
	assert.Equal(t, 500*time.Millisecond, cfg.Redis.Timeout)
	assert.Equal(t, 5*time.Minute, cfg.Auth.AccessTTL)
	assert.Equal(t, 24*time.Hour, cfg.Auth.RefreshTTL)
	assert.Equal(t, 30*time.Second, cfg.Booking.LockTTL)
}

func TestParseInvalid(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
	}{
		{"missing dsn", map[string]string{"AUTH_JWT_SECRET": testSecret}},
		{"missing jwt secret", map[string]string{"PG_DSN": testDSN}},
		{"short jwt secret", validVars(map[string]string{"AUTH_JWT_SECRET": "short"})},
		{"refresh ttl shorter than access", validVars(map[string]string{"AUTH_ACCESS_TTL": "1h", "AUTH_REFRESH_TTL": "30m"})},
		{"unknown env", validVars(map[string]string{"APP_ENV": "staging"})},
		{"bad log level", validVars(map[string]string{"LOG_LEVEL": "verbose"})},
		{"zero timeout", validVars(map[string]string{"HTTP_REQUEST_TIMEOUT": "0s"})},
		{"too many conns", validVars(map[string]string{"PG_MAX_CONNS": "1000"})},
		{"redis addr without port", validVars(map[string]string{"REDIS_ADDR": "localhost"})},
		{"seed outside dev", validVars(map[string]string{"APP_ENV": "prod", "SEED_ON_START": "true"})},
		{"cors wildcard", validVars(map[string]string{"HTTP_CORS_ORIGINS": "*"})},
		{"cors not url", validVars(map[string]string{"HTTP_CORS_ORIGINS": "localhost"})},
		{"unknown timezone", validVars(map[string]string{"APP_TIMEZONE": "Mars/Olympus"})},
		{"lock ttl under a second", validVars(map[string]string{"BOOKING_LOCK_TTL": "500ms"})},
		{"zero lock limit", validVars(map[string]string{"BOOKING_LOCK_LIMIT": "0"})},
		{"zero worker interval", validVars(map[string]string{"WORKER_SOLD_SYNC_INTERVAL": "0s"})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseFrom(tt.vars)
			assert.Error(t, err)
		})
	}
}

func TestSeedOnStartInDev(t *testing.T) {
	cfg, err := parseFrom(validVars(map[string]string{"SEED_ON_START": "true"}))
	require.NoError(t, err)
	assert.True(t, cfg.SeedOnStart)
}
