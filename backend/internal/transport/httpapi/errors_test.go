package httpapi

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func TestResolveDomainError(t *testing.T) {
	tests := []struct {
		err        error
		wantStatus int
		wantCode   string
	}{
		{domain.ErrNotFound, http.StatusNotFound, "not_found"},
		{domain.ErrInvalidInput, http.StatusBadRequest, "invalid_input"},
		{domain.ErrAlreadyExists, http.StatusConflict, "already_exists"},
		{domain.ErrHasDependents, http.StatusConflict, "has_dependents"},
		{domain.ErrEmailTaken, http.StatusConflict, "email_taken"},
		{domain.ErrSessionOverlap, http.StatusConflict, "session_overlap"},
		{domain.ErrSessionStarted, http.StatusBadRequest, "session_started"},
		{domain.ErrSessionHasTickets, http.StatusConflict, "session_has_tickets"},
		{domain.ErrSeatTaken, http.StatusConflict, "seat_taken"},
		{domain.ErrSeatLocked, http.StatusConflict, "seat_locked"},
		{domain.ErrLockExpired, http.StatusGone, "lock_expired"},
		{domain.ErrIdempotencyKeyReused, http.StatusUnprocessableEntity, "idempotency_key_reused"},
		{domain.ErrRequestInProgress, http.StatusConflict, "request_in_progress"},
		{domain.ErrTooManyRequests, http.StatusTooManyRequests, "too_many_requests"},
		{domain.ErrSeatNotInHall, http.StatusBadRequest, "seat_not_in_hall"},
		{domain.ErrRefundTooLate, http.StatusBadRequest, "refund_too_late"},
		{domain.ErrOrderNotRefundable, http.StatusConflict, "order_not_refundable"},
		{domain.ErrInvalidCredentials, http.StatusUnauthorized, "invalid_credentials"},
		{domain.ErrTokenExpired, http.StatusUnauthorized, "token_expired"},
		{domain.ErrUnauthenticated, http.StatusUnauthorized, "unauthorized"},
		{domain.ErrForbidden, http.StatusForbidden, "forbidden"},
		{domain.ErrSelfAction, http.StatusForbidden, "self_action_forbidden"},
		{domain.ErrRootOnly, http.StatusForbidden, "root_only"},
		{domain.ErrRootProtected, http.StatusForbidden, "root_protected"},
	}
	assert.Len(t, tests, len(domainErrors), "у каждой доменной ошибки из таблицы есть проверка")

	for _, tt := range tests {
		t.Run(tt.wantCode, func(t *testing.T) {
			// так ошибка приходит из репозитория: доменная + исходная ошибка Postgres
			wrapped := fmt.Errorf("buy tickets: %w: %w", tt.err, fmt.Errorf("ERROR: something (SQLSTATE 23505)"))

			got := resolveError(wrapped)

			assert.Equal(t, tt.wantStatus, got.status)
			assert.Equal(t, tt.wantCode, got.code)
			assert.NotEmpty(t, got.message)
			assert.NotContains(t, got.message, "SQLSTATE", "детали базы клиенту не уходят")
		})
	}
}

func TestResolveValidationError(t *testing.T) {
	err := fmt.Errorf("bind: %w", &validationError{fields: map[string]string{"email": "Некорректный email"}})

	got := resolveError(err)

	assert.Equal(t, http.StatusBadRequest, got.status)
	assert.Equal(t, "validation_failed", got.code)
	assert.Equal(t, map[string]string{"email": "Некорректный email"}, got.fields)
}
