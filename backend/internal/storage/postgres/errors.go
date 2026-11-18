package postgres

import (
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

// стандартные коды Postgres
const (
	codeStringTooLong       = "22001"
	codeNumericOutOfRange   = "22003"
	codeInvalidText         = "22P02"
	codeNotNullViolation    = "23502"
	codeForeignKeyViolation = "23503"
	codeUniqueViolation     = "23505"
	codeCheckViolation      = "23514"
	codeUndefinedTable      = "42P01"
	codeNoDataFound         = "P0002"
)

// коды из миграции 00002_triggers_procedures.sql
const (
	codeSessionOverlap     = "P0101"
	codeSessionStarted     = "P0102"
	codeSeatNotInHall      = "P0103"
	codeRefundTooLate      = "P0104"
	codeOrderNotRefundable = "P0105"
	codeSessionHasTickets  = "P0106" // 00004_session_guards.sql
)

const (
	constraintActiveSeat    = "uq_ticket_active_seat"
	constraintCustomerEmail = "customers_email_key"
)

// mapError переводит ошибку Postgres в доменную, исходная остаётся в цепочке для логов.
// незнакомые ошибки возвращаются как есть
func mapError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("%w: %w", domain.ErrNotFound, err)
	}
	pgErr, ok := errors.AsType[*pgconn.PgError](err)
	if !ok {
		return err
	}
	if domainErr := domainError(pgErr); domainErr != nil {
		return fmt.Errorf("%w: %w", domainErr, err)
	}
	return err
}

// mapDeleteError нужен при удалении: там нарушение внешнего ключа значит,
// что на запись ещё ссылаются, а не что в запросе неверный id
func mapDeleteError(err error) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == codeForeignKeyViolation {
		return fmt.Errorf("%w: %w", domain.ErrHasDependents, err)
	}
	return mapError(err)
}

func domainError(pgErr *pgconn.PgError) error {
	switch pgErr.Code {
	case codeUniqueViolation:
		switch pgErr.ConstraintName {
		case constraintActiveSeat:
			return domain.ErrSeatTaken
		case constraintCustomerEmail:
			return domain.ErrEmailTaken
		default:
			return domain.ErrAlreadyExists
		}
	case codeForeignKeyViolation, codeCheckViolation, codeNotNullViolation,
		codeInvalidText, codeStringTooLong, codeNumericOutOfRange:
		return domain.ErrInvalidInput
	case codeNoDataFound:
		return domain.ErrNotFound
	case codeSessionOverlap:
		return domain.ErrSessionOverlap
	case codeSessionStarted:
		return domain.ErrSessionStarted
	case codeSeatNotInHall:
		return domain.ErrSeatNotInHall
	case codeRefundTooLate:
		return domain.ErrRefundTooLate
	case codeOrderNotRefundable:
		return domain.ErrOrderNotRefundable
	case codeSessionHasTickets:
		return domain.ErrSessionHasTickets
	default:
		return nil
	}
}
