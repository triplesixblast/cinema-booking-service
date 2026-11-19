package domain

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrNotFound      = errors.New("not found")
	ErrAlreadyExists = errors.New("already exists")
	ErrInvalidInput  = errors.New("invalid input")
	ErrHasDependents = errors.New("record is referenced by other records")

	ErrEmailTaken = errors.New("email is already taken")

	ErrSessionOverlap    = errors.New("session overlaps another session in the hall")
	ErrSessionStarted    = errors.New("session has already started")
	ErrSessionHasTickets = errors.New("session has sold tickets, only the price can change")

	ErrSeatTaken     = errors.New("seat is already sold")
	ErrSeatLocked    = errors.New("seat is held by another customer")
	ErrSeatNotInHall = errors.New("seat does not belong to the session hall")

	ErrLockExpired = errors.New("seat locks expired or changed")

	ErrIdempotencyKeyReused = errors.New("idempotency key was used for another request")
	ErrRequestInProgress    = errors.New("request with this idempotency key is in progress")

	ErrTooManyRequests = errors.New("too many requests")

	ErrRefundTooLate      = errors.New("less than an hour before the session")
	ErrOrderNotRefundable = errors.New("order is not paid or already refunded")

	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthenticated    = errors.New("authentication required")
	ErrTokenExpired       = errors.New("access token expired")
	ErrForbidden          = errors.New("access denied")

	ErrSelfAction    = errors.New("admin cannot delete own account")
	ErrRootOnly      = errors.New("only the root admin can manage admins and roles")
	ErrRootProtected = errors.New("root admin cannot be deleted, demoted or assigned")
)

// SeatsUnavailableError говорит, какие из выбранных мест не удалось взять.
// Err — ErrSeatTaken или ErrSeatLocked
type SeatsUnavailableError struct {
	Err     error
	SeatIDs []int32
}

func (e *SeatsUnavailableError) Error() string {
	return fmt.Sprintf("seats %v: %v", e.SeatIDs, e.Err)
}

func (e *SeatsUnavailableError) Unwrap() error { return e.Err }

// RateLimitError — попытки кончились, следующая будет разрешена через RetryAfter
type RateLimitError struct {
	RetryAfter time.Duration
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("too many requests, retry after %s", e.RetryAfter)
}

func (e *RateLimitError) Unwrap() error { return ErrTooManyRequests }
