package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
)

type fakeOrders struct {
	order domain.Order
	err   error

	called bool
	in     domain.CheckoutInput
}

func (f *fakeOrders) Checkout(_ context.Context, in domain.CheckoutInput) (domain.Order, error) {
	f.called, f.in = true, in
	return f.order, f.err
}

func newOrderServer(t *testing.T, fake *fakeOrders) *Server {
	t.Helper()
	return NewServer(testConfig(), logging.New(&bytes.Buffer{}, slog.LevelDebug),
		Deps{Auth: tokenAuth{}, Orders: fake})
}

func sendCheckout(t *testing.T, s *Server, body, key string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/v1/orders/checkout", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set(echo.HeaderAuthorization, "Bearer "+customerToken)
	if key != "" {
		req.Header.Set(headerIdempotencyKey, key)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func TestCheckoutNeedsLogin(t *testing.T) {
	fake := &fakeOrders{}

	rec := send(t, newOrderServer(t, fake), http.MethodPost, "/api/v1/orders/checkout", `{"session_id":4,"seat_ids":[1]}`, "")

	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.False(t, fake.called)
}

func TestCheckoutCreatesOrder(t *testing.T) {
	fake := &fakeOrders{order: domain.Order{
		ID:        42,
		Status:    domain.OrderPaid,
		CreatedAt: time.Date(2026, 11, 13, 1, 30, 5, 123456000, msk),
		Total:     decimal.RequireFromString("750"),
		Tickets: []domain.Ticket{{
			ID: 100, SessionID: 4, SeatID: 3, Row: 2, Number: 1, SeatType: domain.SeatVIP,
			Price: decimal.RequireFromString("450"), Status: domain.TicketActive,
		}},
	}}

	rec := sendCheckout(t, newOrderServer(t, fake), `{"session_id":4,"seat_ids":[3,1]}`, "6f1c2b7e-0d4a-4c1e-9a55-2f0f6b1d9c3e")

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, domain.CheckoutInput{
		CustomerID:     1,
		IdempotencyKey: "6f1c2b7e-0d4a-4c1e-9a55-2f0f6b1d9c3e",
		SessionID:      4,
		SeatIDs:        []int32{3, 1},
	}, fake.in)
	assert.JSONEq(t, `{
		"id": 42, "status": "paid", "created_at": "2026-11-13T01:30:05+03:00", "total": "750.00",
		"tickets": [{"id": 100, "session_id": 4, "seat_id": 3, "row": 2, "number": 1,
		             "seat_type": "vip", "price": "450.00", "status": "active"}]
	}`, rec.Body.String())
}

func TestCheckoutValidation(t *testing.T) {
	keyHint := map[string]string{headerIdempotencyKey: "Обязательный заголовок: до 64 символов, латинские буквы, цифры, «-», «_», «.»"}
	tests := []struct {
		name string
		body string
		key  string
		want map[string]string
	}{
		{"без ключа", `{"session_id":4,"seat_ids":[1]}`, "", keyHint},
		{"ключ кириллицей", `{"session_id":4,"seat_ids":[1]}`, "ключ", keyHint},
		{"слишком длинный ключ", `{"session_id":4,"seat_ids":[1]}`, strings.Repeat("k", 65), keyHint},
		{"пустой запрос", `{}`, "key-1", map[string]string{"session_id": "Обязательное поле", "seat_ids": "Обязательное поле"}},
		{"повтор места", `{"session_id":4,"seat_ids":[1,1]}`, "key-1", map[string]string{"seat_ids": "Значения не должны повторяться"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeOrders{}

			rec := sendCheckout(t, newOrderServer(t, fake), tt.body, tt.key)

			assertFields(t, rec, tt.want)
			assert.False(t, fake.called)
		})
	}
}

func TestCheckoutErrors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrLockExpired, http.StatusGone, "lock_expired"},
		{domain.ErrIdempotencyKeyReused, http.StatusUnprocessableEntity, "idempotency_key_reused"},
		{domain.ErrRequestInProgress, http.StatusConflict, "request_in_progress"},
		{fmt.Errorf("buy tickets: %w", domain.ErrSeatTaken), http.StatusConflict, "seat_taken"},
		{domain.ErrSessionStarted, http.StatusBadRequest, "session_started"},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			rec := sendCheckout(t, newOrderServer(t, &fakeOrders{err: tt.err}), `{"session_id":4,"seat_ids":[1]}`, "key-1")

			require.Equal(t, tt.status, rec.Code, rec.Body.String())
			assert.Equal(t, tt.code, decodeJSON[errorBody](t, rec).Error.Code)
		})
	}
}
