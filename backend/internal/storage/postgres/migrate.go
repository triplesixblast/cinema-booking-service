package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/triplesixblast/cinema-booking-service/backend/migrations"
)

var ErrNothingToRollback = errors.New("no applied migrations to roll back")

type Migrator struct {
	provider *goose.Provider
	log      *slog.Logger
}

type MigrationStatus struct {
	Version   int64
	File      string
	Applied   bool
	AppliedAt time.Time
}

func NewMigrator(pool *pgxpool.Pool, log *slog.Logger) (*Migrator, error) {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return nil, fmt.Errorf("create migration locker: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, stdlib.OpenDBFromPool(pool), migrations.FS(),
		goose.WithSessionLocker(locker))
	if err != nil {
		return nil, fmt.Errorf("create migration provider: %w", err)
	}
	return &Migrator{provider: provider, log: log}, nil
}

// Close закрывает только обёртку database/sql, сам пул остаётся открытым
func (m *Migrator) Close() error {
	return m.provider.Close()
}

func (m *Migrator) Up(ctx context.Context) error {
	results, err := m.provider.Up(ctx)
	if pe, ok := errors.AsType[*goose.PartialError](err); ok {
		m.logResults(ctx, "migration applied", pe.Applied)
		return fmt.Errorf("apply migration %s: %w", pe.Failed.Source.Path, pe.Err)
	}
	if err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	m.logResults(ctx, "migration applied", results)

	version, err := m.provider.GetDBVersion(ctx)
	if err != nil {
		return fmt.Errorf("get schema version: %w", err)
	}
	m.log.InfoContext(ctx, "database schema is up to date", slog.Int64("version", version))
	return nil
}

func (m *Migrator) Down(ctx context.Context) error {
	result, err := m.provider.Down(ctx)
	if errors.Is(err, goose.ErrNoNextVersion) {
		return ErrNothingToRollback
	}
	if err != nil {
		return fmt.Errorf("roll back migration: %w", err)
	}
	m.logResults(ctx, "migration rolled back", []*goose.MigrationResult{result})
	return nil
}

func (m *Migrator) Status(ctx context.Context) ([]MigrationStatus, error) {
	statuses, err := m.provider.Status(ctx)
	if err != nil {
		return nil, fmt.Errorf("get migration status: %w", err)
	}
	out := make([]MigrationStatus, 0, len(statuses))
	for _, s := range statuses {
		out = append(out, MigrationStatus{
			Version:   s.Source.Version,
			File:      s.Source.Path,
			Applied:   s.State == goose.StateApplied,
			AppliedAt: s.AppliedAt,
		})
	}
	return out, nil
}

func (m *Migrator) logResults(ctx context.Context, msg string, results []*goose.MigrationResult) {
	for _, r := range results {
		m.log.InfoContext(ctx, msg,
			slog.Int64("version", r.Source.Version),
			slog.String("file", r.Source.Path),
			slog.Float64("duration_ms", float64(r.Duration.Microseconds())/1000),
		)
	}
}
