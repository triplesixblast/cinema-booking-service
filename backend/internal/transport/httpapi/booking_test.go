package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
)

type fakeBooking struct {
	err     error
	cart    domain.Cart
	hasCart bool

	called   bool
	customer int32
	session  int32
	seatIDs  []int32
}

func (f *fakeBooking) SeatMap(_ context.Context, sessionID, customerID int32) ([]domain.SeatState, error) {
	f.called, f.session, f.customer = true, sessionID, customerID
	return []domain.SeatState{
		{Seat: domain.Seat{ID: 1, Row: 1, Number: 1, Type: domain.SeatStandard, Price: decimal.RequireFromString("300")}, Status: domain.SeatFree},
		{Seat: domain.Seat{ID: 3, Row: 2, Number: 1, Type: domain.SeatVIP, Price: decimal.RequireFromString("450")}, Status: domain.SeatMine},
	}, f.err
}

func (f *fakeBooking) Lock(_ context.Context, customerID, sessionID int32, seatIDs []int32) (domain.Cart, error) {
	f.called, f.customer, f.session, f.seatIDs = true, customerID, sessionID, seatIDs
	return f.cart, f.err
}

func (f *fakeBooking) Unlock(_ context.Context, customerID, sessionID int32) error {
	f.called, f.customer, f.session = true, customerID, sessionID
	return f.err
}

func (f *fakeBooking) Cart(_ context.Context, customerID int32) (domain.Cart, bool, error) {
	f.called, f.customer = true, customerID
	return f.cart, f.hasCart, f.err
}

func newBookingServer(t *testing.T, fake *fakeBooking) *Server {
	t.Helper()
	return NewServer(testConfig(), logging.New(&bytes.Buffer{}, slog.LevelDebug),
		Deps{Auth: tokenAuth{}, Booking: fake})
}

func testCart() domain.Cart {
	return domain.Cart{
		SessionID: 4,
		Seats: []domain.CartSeat{
			{SeatID: 1, Price: decimal.RequireFromString("300")},
			{SeatID: 3, Price: decimal.RequireFromString("450")},
		},
		ExpiresAt: time.Now().In(msk).Add(10 * time.Minute),
	}
}

func TestSeatMapForGuestAndCustomer(t *testing.T) {
	fake := &fakeBooking{}
	s := newBookingServer(t, fake)

	rec := send(t, s, http.MethodGet, "/api/v1/sessions/4/seats", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, int32(4), fake.session)
	assert.Zero(t, fake.customer, "гость")
	assert.JSONEq(t, `{"session_id": 4, "seats": [
		{"id": 1, "row": 1, "number": 1, "seat_type": "standard", "price": "300.00", "status": "free"},
		{"id": 3, "row": 2, "number": 1, "seat_type": "vip", "price": "450.00", "status": "mine"}
	]}`, rec.Body.String())

	rec = send(t, s, http.MethodGet, "/api/v1/sessions/4/seats", "", customerToken)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int32(1), fake.customer)

	fake.called = false
	rec = send(t, s, http.MethodGet, "/api/v1/sessions/4/seats", "", "expired-token")
	assert.Equal(t, http.StatusUnauthorized, rec.Code, "просроченный токен не превращает клиента в гостя молча")
	assert.False(t, fake.called)
}

func TestBookingNeedsLogin(t *testing.T) {
	for _, rt := range []struct{ method, target, body string }{
		{http.MethodPost, "/api/v1/sessions/4/lock", `{"seat_ids":[1]}`},
		{http.MethodDelete, "/api/v1/sessions/4/lock", ""},
		{http.MethodGet, "/api/v1/checkout", ""},
	} {
		fake := &fakeBooking{}
		rec := send(t, newBookingServer(t, fake), rt.method, rt.target, rt.body, "")

		assert.Equal(t, http.StatusUnauthorized, rec.Code, rt.method+" "+rt.target)
		assert.False(t, fake.called)
	}
}

func TestLockSeats(t *testing.T) {
	fake := &fakeBooking{cart: testCart()}

	rec := send(t, newBookingServer(t, fake), http.MethodPost, "/api/v1/sessions/4/lock", `{"seat_ids":[3,1]}`, customerToken)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, int32(1), fake.customer)
	assert.Equal(t, int32(4), fake.session)
	assert.Equal(t, []int32{3, 1}, fake.seatIDs)

	body := decodeJSON[cartResponse](t, rec)
	assert.Equal(t, int32(4), body.SessionID)
	assert.Equal(t, []cartSeatResponse{{SeatID: 1, Price: "300.00"}, {SeatID: 3, Price: "450.00"}}, body.Seats)
	assert.Equal(t, "750.00", body.Total)
	assert.InDelta(t, 600, body.ExpiresIn, 1)

	raw := decodeJSON[struct {
		ExpiresAt string `json:"expires_at"`
	}](t, rec)
	assert.Regexp(t, `^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+03:00$`, raw.ExpiresAt, "со смещением и без долей секунды")
}

func TestLockValidation(t *testing.T) {
	tests := []struct {
		body string
		want map[string]string
	}{
		{`{}`, map[string]string{"seat_ids": "Обязательное поле"}},
		{`{"seat_ids":[]}`, map[string]string{"seat_ids": "Элементов не меньше 1"}},
		{`{"seat_ids":[1,1]}`, map[string]string{"seat_ids": "Значения не должны повторяться"}},
		{`{"seat_ids":[1,2,3,4,5,6,7,8,9,10,11]}`, map[string]string{"seat_ids": "Элементов не больше 10"}},
		{`{"seat_ids":[0]}`, map[string]string{"seat_ids[0]": "Не меньше 1"}},
	}
	for _, tt := range tests {
		t.Run(tt.body, func(t *testing.T) {
			fake := &fakeBooking{}

			rec := send(t, newBookingServer(t, fake), http.MethodPost, "/api/v1/sessions/4/lock", tt.body, customerToken)

			assertFields(t, rec, tt.want)
			assert.False(t, fake.called)
		})
	}
}

func TestLockConflict(t *testing.T) {
	fake := &fakeBooking{err: &domain.SeatsUnavailableError{Err: domain.ErrSeatLocked, SeatIDs: []int32{3}}}

	rec := send(t, newBookingServer(t, fake), http.MethodPost, "/api/v1/sessions/4/lock", `{"seat_ids":[1,3]}`, customerToken)

	require.Equal(t, http.StatusConflict, rec.Code)
	assert.JSONEq(t, `{"error": {"code": "seat_locked", "message": "Место уже выбрал другой покупатель", "seat_ids": [3]}}`,
		rec.Body.String())
}

func TestLockRateLimited(t *testing.T) {
	fake := &fakeBooking{err: &domain.RateLimitError{RetryAfter: 41500 * time.Millisecond}}

	rec := send(t, newBookingServer(t, fake), http.MethodPost, "/api/v1/sessions/4/lock", `{"seat_ids":[1]}`, customerToken)

	require.Equal(t, http.StatusTooManyRequests, rec.Code)
	assert.Equal(t, "42", rec.Header().Get(echo.HeaderRetryAfter))
	assert.Equal(t, "too_many_requests", decodeJSON[errorBody](t, rec).Error.Code)
}

func TestUnlockSeats(t *testing.T) {
	fake := &fakeBooking{}

	rec := send(t, newBookingServer(t, fake), http.MethodDelete, "/api/v1/sessions/4/lock", "", customerToken)

	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, int32(1), fake.customer)
	assert.Equal(t, int32(4), fake.session)
}

func TestCheckout(t *testing.T) {
	fake := &fakeBooking{}
	s := newBookingServer(t, fake)

	rec := send(t, s, http.MethodGet, "/api/v1/checkout", "", customerToken)
	assert.Equal(t, http.StatusNoContent, rec.Code, "пустая корзина")
	assert.Empty(t, rec.Body.String())

	fake.cart, fake.hasCart = testCart(), true
	rec = send(t, s, http.MethodGet, "/api/v1/checkout", "", customerToken)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "750.00", decodeJSON[cartResponse](t, rec).Total)
	assert.Equal(t, int32(1), fake.customer)
}
