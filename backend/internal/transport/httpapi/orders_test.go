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
	page  domain.Page[domain.Order]
	err   error

	called   bool
	in       domain.CheckoutInput
	customer int32
	orderID  int32
	q        domain.ListQuery
}

func (f *fakeOrders) Checkout(_ context.Context, in domain.CheckoutInput) (domain.Order, error) {
	f.called, f.in = true, in
	return f.order, f.err
}

func (f *fakeOrders) Orders(_ context.Context, customerID int32, q domain.ListQuery) (domain.Page[domain.Order], error) {
	f.called, f.customer, f.q = true, customerID, q
	return f.page, f.err
}

func (f *fakeOrders) Refund(_ context.Context, customerID, orderID int32) (domain.Order, error) {
	f.called, f.customer, f.orderID = true, customerID, orderID
	return f.order, f.err
}

// сеанс далеко в будущем, чтобы оплаченный заказ можно было вернуть
func testOrder(status domain.OrderStatus) domain.Order {
	return domain.Order{
		ID:        42,
		Status:    status,
		CreatedAt: time.Date(2026, 11, 13, 1, 30, 5, 123456000, msk),
		Total:     decimal.RequireFromString("450"),
		Session: domain.Session{
			ID:       4,
			StartsAt: time.Date(2099, 1, 1, 19, 0, 0, 0, msk),
			Movie:    domain.SessionMovie{ID: 1, Title: "Звёздный путь домой", DurationMin: 142, AgeRating: "12+"},
			Hall:     domain.SessionHall{ID: 3, Name: "IMAX", Type: domain.HallType("IMAX")},
		},
		Tickets: []domain.Ticket{{
			ID: 100, SeatID: 3, Row: 2, Number: 1, SeatType: domain.SeatVIP,
			Price: decimal.RequireFromString("450"), Status: domain.TicketActive,
		}},
	}
}

const testOrderJSON = `{
	"id": 42, "status": "paid", "created_at": "2026-11-13T01:30:05+03:00", "total": "450.00", "refundable": true,
	"session": {"id": 4, "starts_at": "2099-01-01T19:00:00+03:00", "ends_at": "2099-01-01T21:22:00+03:00",
	            "movie": {"id": 1, "title": "Звёздный путь домой", "duration_min": 142, "age_rating": "12+"},
	            "hall": {"id": 3, "name": "IMAX", "hall_type": "IMAX"}},
	"tickets": [{"id": 100, "seat_id": 3, "row": 2, "number": 1, "seat_type": "vip", "price": "450.00", "status": "active"}]
}`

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

func TestOrdersNeedLogin(t *testing.T) {
	for _, rt := range []struct{ method, target, body string }{
		{http.MethodPost, "/api/v1/orders/checkout", `{"session_id":4,"seat_ids":[1]}`},
		{http.MethodGet, "/api/v1/orders/my", ""},
		{http.MethodPost, "/api/v1/orders/42/refund", ""},
	} {
		fake := &fakeOrders{}
		rec := send(t, newOrderServer(t, fake), rt.method, rt.target, rt.body, "")

		assert.Equal(t, http.StatusUnauthorized, rec.Code, rt.method+" "+rt.target)
		assert.False(t, fake.called)
	}
}

func TestCheckoutCreatesOrder(t *testing.T) {
	fake := &fakeOrders{order: testOrder(domain.OrderPaid)}

	rec := sendCheckout(t, newOrderServer(t, fake), `{"session_id":4,"seat_ids":[3,1]}`, "6f1c2b7e-0d4a-4c1e-9a55-2f0f6b1d9c3e")

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, domain.CheckoutInput{
		CustomerID:     1,
		IdempotencyKey: "6f1c2b7e-0d4a-4c1e-9a55-2f0f6b1d9c3e",
		SessionID:      4,
		SeatIDs:        []int32{3, 1},
	}, fake.in)
	assert.JSONEq(t, testOrderJSON, rec.Body.String())
}

func TestMyOrders(t *testing.T) {
	refunded := testOrder(domain.OrderRefunded)
	refunded.ID = 41
	fake := &fakeOrders{page: domain.Page[domain.Order]{Items: []domain.Order{testOrder(domain.OrderPaid), refunded}, Total: 7}}

	rec := send(t, newOrderServer(t, fake), http.MethodGet, "/api/v1/orders/my?limit=2&offset=4", "", customerToken)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, int32(1), fake.customer)
	assert.Equal(t, domain.ListQuery{Limit: 2, Offset: 4}, fake.q)

	body := decodeJSON[pageResponse[orderResponse]](t, rec)
	assert.Equal(t, int64(7), body.Total)
	require.Len(t, body.Items, 2)
	assert.True(t, body.Items[0].Refundable)
	assert.False(t, body.Items[1].Refundable, "возвращённый заказ второй раз не вернуть")

	rec = send(t, newOrderServer(t, fake), http.MethodGet, "/api/v1/orders/my", "", customerToken)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, domain.ListQuery{Limit: defaultPageLimit}, fake.q)
}

func TestRefundOrder(t *testing.T) {
	fake := &fakeOrders{order: testOrder(domain.OrderRefunded)}

	rec := send(t, newOrderServer(t, fake), http.MethodPost, "/api/v1/orders/42/refund", "", customerToken)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, int32(1), fake.customer)
	assert.Equal(t, int32(42), fake.orderID)
	body := decodeJSON[orderResponse](t, rec)
	assert.Equal(t, "refunded", body.Status)
	assert.False(t, body.Refundable)

	fake.called = false
	rec = send(t, newOrderServer(t, fake), http.MethodPost, "/api/v1/orders/abc/refund", "", customerToken)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.False(t, fake.called)
}

func TestRefundErrors(t *testing.T) {
	tests := []struct {
		err    error
		status int
		code   string
	}{
		{domain.ErrNotFound, http.StatusNotFound, "not_found"},
		{domain.ErrRefundTooLate, http.StatusBadRequest, "refund_too_late"},
		{domain.ErrOrderNotRefundable, http.StatusConflict, "order_not_refundable"},
	}
	for _, tt := range tests {
		t.Run(tt.code, func(t *testing.T) {
			rec := send(t, newOrderServer(t, &fakeOrders{err: tt.err}), http.MethodPost, "/api/v1/orders/42/refund", "", customerToken)

			require.Equal(t, tt.status, rec.Code, rec.Body.String())
			assert.Equal(t, tt.code, decodeJSON[errorBody](t, rec).Error.Code)
		})
	}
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
