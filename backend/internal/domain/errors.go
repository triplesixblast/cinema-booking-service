package domain

import "errors"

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
	ErrSeatNotInHall = errors.New("seat does not belong to the session hall")

	ErrRefundTooLate      = errors.New("less than an hour before the session")
	ErrOrderNotRefundable = errors.New("order is not paid or already refunded")

	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrUnauthenticated    = errors.New("authentication required")
	ErrTokenExpired       = errors.New("access token expired")
	ErrForbidden          = errors.New("access denied")

	ErrSelfAction = errors.New("admin cannot delete or demote own account")
)
