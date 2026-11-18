package postgres

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func TestMapError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want error
	}{
		{"no rows", pgx.ErrNoRows, domain.ErrNotFound},
		{"seat taken", &pgconn.PgError{Code: "23505", ConstraintName: "uq_ticket_active_seat"}, domain.ErrSeatTaken},
		{"email taken", &pgconn.PgError{Code: "23505", ConstraintName: "customers_email_key"}, domain.ErrEmailTaken},
		{"other unique", &pgconn.PgError{Code: "23505", ConstraintName: "genres_name_key"}, domain.ErrAlreadyExists},
		{"foreign key", &pgconn.PgError{Code: "23503", ConstraintName: "tickets_seat_id_fkey"}, domain.ErrInvalidInput},
		{"check", &pgconn.PgError{Code: "23514"}, domain.ErrInvalidInput},
		{"not null", &pgconn.PgError{Code: "23502"}, domain.ErrInvalidInput},
		{"invalid text", &pgconn.PgError{Code: "22P02"}, domain.ErrInvalidInput},
		{"string too long", &pgconn.PgError{Code: "22001"}, domain.ErrInvalidInput},
		{"numeric out of range", &pgconn.PgError{Code: "22003"}, domain.ErrInvalidInput},
		{"order not found", &pgconn.PgError{Code: "P0002"}, domain.ErrNotFound},
		{"session overlap", &pgconn.PgError{Code: "P0101"}, domain.ErrSessionOverlap},
		{"session started", &pgconn.PgError{Code: "P0102"}, domain.ErrSessionStarted},
		{"seat not in hall", &pgconn.PgError{Code: "P0103"}, domain.ErrSeatNotInHall},
		{"refund too late", &pgconn.PgError{Code: "P0104"}, domain.ErrRefundTooLate},
		{"order not refundable", &pgconn.PgError{Code: "P0105"}, domain.ErrOrderNotRefundable},
		{"session has tickets", &pgconn.PgError{Code: "P0106"}, domain.ErrSessionHasTickets},
		{"wrapped", fmt.Errorf("query: %w", &pgconn.PgError{Code: "P0101"}), domain.ErrSessionOverlap},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapError(tt.err)

			require.ErrorIs(t, got, tt.want)
			assert.ErrorIs(t, got, tt.err, "исходная ошибка должна остаться в цепочке")
		})
	}
}

func TestMapErrorPassesThrough(t *testing.T) {
	require.NoError(t, mapError(nil))

	plain := errors.New("connection refused")
	assert.Same(t, plain, mapError(plain))

	// P0001 — RAISE без своего кода, 40001 — сбой сериализации: доменных ошибок для них нет
	for _, code := range []string{"P0001", "40001", "42P01"} {
		unknown := &pgconn.PgError{Code: code}
		assert.Same(t, unknown, mapError(unknown), code)
	}
}

func TestMapDeleteError(t *testing.T) {
	fk := &pgconn.PgError{Code: "23503", ConstraintName: "sessions_movie_id_fkey"}

	got := mapDeleteError(fk)
	require.ErrorIs(t, got, domain.ErrHasDependents)
	require.NotErrorIs(t, got, domain.ErrInvalidInput)
	require.ErrorIs(t, got, error(fk))

	require.ErrorIs(t, mapDeleteError(pgx.ErrNoRows), domain.ErrNotFound)
	require.NoError(t, mapDeleteError(nil))
}

func TestExecByID(t *testing.T) {
	require.NoError(t, execByID("delete", "genre", 5, 1, nil))

	notFound := execByID("delete", "genre", 5, 0, nil)
	require.ErrorIs(t, notFound, domain.ErrNotFound)
	require.EqualError(t, notFound, "delete genre 5: not found")

	failed := execByID("update", "movie", 7, 0, domain.ErrInvalidInput)
	require.ErrorIs(t, failed, domain.ErrInvalidInput)
	require.NotErrorIs(t, failed, domain.ErrNotFound, "ошибка запроса важнее нуля строк")
	require.EqualError(t, failed, "update movie 7: invalid input")
}
