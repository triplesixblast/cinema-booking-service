package config

import (
	"log/slog"
	"testing"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testDSN = "postgres://cinema:cinema@localhost:5432/cinema?sslmode=disable"

func parseFrom(vars map[string]string) (Config, error) {
	return parse(env.Options{Environment: vars})
}

func TestParseDefaults(t *testing.T) {
	cfg, err := parseFrom(map[string]string{"PG_DSN": testDSN})
	require.NoError(t, err)

	assert.Equal(t, EnvDev, cfg.Env)
	assert.True(t, cfg.IsDev())
	assert.Equal(t, slog.LevelInfo, cfg.LogLevel)
	assert.False(t, cfg.MigrateOnStart)
	assert.Equal(t, ":8080", cfg.HTTP.Addr)
	assert.Equal(t, 10*time.Second, cfg.HTTP.RequestTimeout)
	assert.Empty(t, cfg.HTTP.CORSOrigins)
	assert.Equal(t, int32(10), cfg.Postgres.MaxConns)
	assert.Equal(t, "localhost:6379", cfg.Redis.Addr)
	require.NotNil(t, cfg.Location)
	assert.Equal(t, "Europe/Moscow", cfg.Location.String())
}

func TestParseOverrides(t *testing.T) {
	cfg, err := parseFrom(map[string]string{
		"APP_ENV":           "prod",
		"LOG_LEVEL":         "debug",
		"MIGRATE_ON_START":  "true",
		"PG_DSN":            testDSN,
		"PG_MAX_CONNS":      "25",
		"HTTP_CORS_ORIGINS": "http://localhost:5173,http://localhost:3000",
		"REDIS_TIMEOUT":     "500ms",
	})
	require.NoError(t, err)

	assert.False(t, cfg.IsDev())
	assert.Equal(t, slog.LevelDebug, cfg.LogLevel)
	assert.True(t, cfg.MigrateOnStart)
	assert.Equal(t, int32(25), cfg.Postgres.MaxConns)
	assert.Equal(t, []string{"http://localhost:5173", "http://localhost:3000"}, cfg.HTTP.CORSOrigins)
	assert.Equal(t, 500*time.Millisecond, cfg.Redis.Timeout)
}

func TestParseInvalid(t *testing.T) {
	tests := []struct {
		name string
		vars map[string]string
	}{
		{"missing dsn", map[string]string{}},
		{"unknown env", map[string]string{"PG_DSN": testDSN, "APP_ENV": "staging"}},
		{"bad log level", map[string]string{"PG_DSN": testDSN, "LOG_LEVEL": "verbose"}},
		{"zero timeout", map[string]string{"PG_DSN": testDSN, "HTTP_REQUEST_TIMEOUT": "0s"}},
		{"too many conns", map[string]string{"PG_DSN": testDSN, "PG_MAX_CONNS": "1000"}},
		{"redis addr without port", map[string]string{"PG_DSN": testDSN, "REDIS_ADDR": "localhost"}},
		{"cors wildcard", map[string]string{"PG_DSN": testDSN, "HTTP_CORS_ORIGINS": "*"}},
		{"cors not url", map[string]string{"PG_DSN": testDSN, "HTTP_CORS_ORIGINS": "localhost"}},
		{"unknown timezone", map[string]string{"PG_DSN": testDSN, "APP_TIMEZONE": "Mars/Olympus"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := parseFrom(tt.vars)
			assert.Error(t, err)
		})
	}
}
