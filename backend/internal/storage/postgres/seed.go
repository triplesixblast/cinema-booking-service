package postgres

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/triplesixblast/cinema-booking-service/backend/seed"
)

var ErrSchemaNotMigrated = errors.New("database schema is not migrated, run migrations first")

const (
	codeUndefinedTable = "42P01"

	// второй одновременный запуск ждёт первого и видит уже заполненную базу
	seedLockQuery = `SELECT pg_advisory_xact_lock(hashtext('cinema:seed'))`

	hasDataQuery = `
SELECT EXISTS (SELECT 1 FROM genres)
    OR EXISTS (SELECT 1 FROM movies)
    OR EXISTS (SELECT 1 FROM halls)
    OR EXISTS (SELECT 1 FROM customers)
    OR EXISTS (SELECT 1 FROM seat_price_coef)`
)

// Seed загружает тестовые данные одной транзакцией; если в базе уже есть данные, ничего не делает
func Seed(ctx context.Context, pool *pgxpool.Pool, log *slog.Logger) error {
	seeded := false
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, seedLockQuery); err != nil {
			return fmt.Errorf("acquire seed lock: %w", err)
		}
		var hasData bool
		if err := tx.QueryRow(ctx, hasDataQuery).Scan(&hasData); err != nil {
			return fmt.Errorf("check existing data: %w", err)
		}
		if hasData {
			return nil
		}
		if _, err := tx.Exec(ctx, seed.SQL()); err != nil {
			return fmt.Errorf("execute seed: %w", err)
		}
		seeded = true
		return nil
	})
	if err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == codeUndefinedTable {
			return fmt.Errorf("%w: %s", ErrSchemaNotMigrated, pgErr.Message)
		}
		return fmt.Errorf("seed database: %w", err)
	}

	if seeded {
		log.InfoContext(ctx, "seed data loaded")
	} else {
		log.InfoContext(ctx, "seed skipped: database already has data")
	}
	return nil
}
