package booking

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type fakeOrders struct {
	order     domain.Order // его возвращают Buy, ByID и Refund
	err       error        // ошибка Buy
	refundErr error
	page      domain.Page[domain.Order]

	calls     int
	customer  int32
	session   int32
	seatIDs   []int32
	refunded  int32
	listQuery domain.ListQuery
}

func (f *fakeOrders) Buy(_ context.Context, customerID, sessionID int32, seatIDs []int32) (domain.Order, error) {
	f.calls++
	f.customer, f.session, f.seatIDs = customerID, sessionID, seatIDs
	return f.order, f.err
}

func (f *fakeOrders) ByID(_ context.Context, id int32) (domain.Order, error) {
	if id != f.order.ID {
		return domain.Order{}, fmt.Errorf("get order %d: %w", id, domain.ErrNotFound)
	}
	return f.order, nil
}

func (f *fakeOrders) ListByCustomer(_ context.Context, customerID int32, q domain.ListQuery) (domain.Page[domain.Order], error) {
	f.customer, f.listQuery = customerID, q
	return f.page, nil
}

func (f *fakeOrders) Refund(_ context.Context, id int32) (domain.Order, error) {
	f.refunded = id
	if f.refundErr != nil {
		return domain.Order{}, f.refundErr
	}
	order := f.order
	order.Status = domain.OrderRefunded
	return order, nil
}

type fakeIdempotency struct {
	rec     domain.IdempotencyRecord
	taken   bool
	saveErr error

	key         string
	fingerprint string
	pendingTTL  time.Duration
	saved       *domain.IdempotencyRecord
	resultTTL   time.Duration
	forgotten   bool
}

func (f *fakeIdempotency) Claim(_ context.Context, _ int32, key, fingerprint string, ttl time.Duration) (domain.IdempotencyRecord, bool, error) {
	f.key, f.fingerprint, f.pendingTTL = key, fingerprint, ttl
	return f.rec, !f.taken, nil
}

func (f *fakeIdempotency) Save(_ context.Context, _ int32, _ string, rec domain.IdempotencyRecord, ttl time.Duration) error {
	f.saved, f.resultTTL = &rec, ttl
	return f.saveErr
}

func (f *fakeIdempotency) Forget(context.Context, int32, string) error {
	f.forgotten = true
	return nil
}

type fakeTop struct {
	err     error
	day     time.Time
	movie   int32
	tickets int
}

func (f *fakeTop) Add(_ context.Context, day time.Time, movieID int32, tickets int) error {
	f.day, f.movie, f.tickets = day, movieID, tickets
	return f.err
}

func (f *fakeTop) Remove(_ context.Context, day time.Time, movieID int32, tickets int) error {
	f.day, f.movie, f.tickets = day, movieID, -tickets
	return f.err
}

func testOrder() domain.Order {
	ticket := func(id, seatID, row, number int32, price string) domain.Ticket {
		return domain.Ticket{
			ID: id, SeatID: seatID, Row: row, Number: number,
			SeatType: domain.SeatStandard, Price: decimal.RequireFromString(price), Status: domain.TicketActive,
		}
	}
	return domain.Order{
		ID:         42,
		CustomerID: me,
		Status:     domain.OrderPaid,
		CreatedAt:  time.Date(2026, 11, 12, 22, 30, 0, 0, time.UTC),
		Total:      decimal.RequireFromString("750"),
		Session:    domain.Session{ID: 7, StartsAt: testNow.Add(5 * time.Hour), Movie: domain.SessionMovie{ID: movieID}},
		Tickets:    []domain.Ticket{ticket(100, 1, 1, 1, "300"), ticket(101, 3, 2, 1, "450")},
	}
}

// клиент держит места 1 и 3 сеанса 7
func readyToCheckout() *fixture {
	f := newFixture()
	f.locks.cart = domain.Cart{SessionID: 7, Seats: []domain.CartSeat{{SeatID: 1}, {SeatID: 3}}}
	f.locks.hasCart = true
	f.locks.holders = map[int32]int32{1: me, 3: me}
	f.locks.released = []int32{1, 3}
	f.orders.order = testOrder()
	return f
}

func checkoutInput(seats ...int32) domain.CheckoutInput {
	return domain.CheckoutInput{CustomerID: me, IdempotencyKey: "key-1", SessionID: 7, SeatIDs: seats}
}

func TestCheckout(t *testing.T) {
	f := readyToCheckout()
	f.locks.released = []int32{1, 3, 4}

	order, err := f.service().Checkout(t.Context(), checkoutInput(3, 1))

	require.NoError(t, err)
	assert.Equal(t, testOrder(), order)
	assert.Equal(t, []int32{1, 3}, f.orders.seatIDs, "места по порядку")
	assert.Equal(t, me, f.orders.customer)
	assert.Equal(t, int32(7), f.orders.session)

	assert.Equal(t, "key-1", f.idem.key)
	assert.Equal(t, "7:[1 3]", f.idem.fingerprint, "порядок мест в запросе не важен")
	assert.Equal(t, idempotencyPendingTTL, f.idem.pendingTTL)
	require.NotNil(t, f.idem.saved)
	assert.Equal(t, "7:[1 3]", f.idem.saved.Fingerprint)
	assert.Equal(t, idempotencyResultTTL, f.idem.resultTTL)
	assert.False(t, f.idem.forgotten)

	assert.Equal(t, []int32{1, 3}, f.sold.added)
	assert.Equal(t, me, f.locks.customer, "блокировки клиента сняты")
	assert.Equal(t, movieID, f.top.movie)
	assert.Equal(t, 2, f.top.tickets)
	assert.Equal(t, "2026-11-13", f.top.day.Format(time.DateOnly), "день продажи по Москве")

	assert.Equal(t, []domain.SeatEvent{
		{Type: domain.EventSeatSold, SessionID: 7, SeatIDs: []int32{1, 3}},
		{Type: domain.EventSeatReleased, SessionID: 7, SeatIDs: []int32{4}},
	}, f.events.events, "место 4 добавили в корзину в другой вкладке, оно не продано")

	assert.Equal(t, []error{nil}, f.metrics.checkouts)
	assert.Equal(t, 2, f.metrics.sold)
	assert.Empty(t, f.metrics.syncFailed)
}

func TestCheckoutRepeatedKey(t *testing.T) {
	saved, err := json.Marshal(testOrder())
	require.NoError(t, err)

	t.Run("тот же запрос получает тот же заказ", func(t *testing.T) {
		f := readyToCheckout()
		f.idem.taken = true
		f.idem.rec = domain.IdempotencyRecord{Fingerprint: "7:[1 3]", Response: saved}

		order, err := f.service().Checkout(t.Context(), checkoutInput(1, 3))

		require.NoError(t, err)
		want := testOrder()
		assert.Equal(t, want.ID, order.ID)
		assert.True(t, want.CreatedAt.Equal(order.CreatedAt))
		assert.Equal(t, want.Tickets, order.Tickets)
		assert.Zero(t, f.orders.calls, "второй раз не покупаем")
		assert.Nil(t, f.idem.saved)
		assert.Empty(t, f.events.events)
		assert.Empty(t, f.metrics.checkouts, "повтор — не новая покупка")
		assert.Zero(t, f.metrics.sold)
	})

	tests := []struct {
		name    string
		rec     domain.IdempotencyRecord
		wantErr error
	}{
		{"ключ от другого запроса", domain.IdempotencyRecord{Fingerprint: "7:[1 2]", Response: saved}, domain.ErrIdempotencyKeyReused},
		{"первый запрос ещё идёт", domain.IdempotencyRecord{Fingerprint: "7:[1 3]"}, domain.ErrRequestInProgress},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := readyToCheckout()
			f.idem.taken, f.idem.rec = true, tt.rec

			_, err := f.service().Checkout(t.Context(), checkoutInput(1, 3))

			require.ErrorIs(t, err, tt.wantErr)
			assert.Zero(t, f.orders.calls)
			assert.False(t, f.idem.forgotten, "чужую запись не трогаем")
		})
	}
}

func TestCheckoutLockExpired(t *testing.T) {
	tests := []struct {
		name    string
		prepare func(*fixture)
	}{
		{"корзины нет", func(f *fixture) { f.locks.hasCart = false }},
		{"корзина от другого сеанса", func(f *fixture) { f.locks.cart.SessionID = 8 }},
		{"в корзине другие места", func(f *fixture) { f.locks.cart.Seats = f.locks.cart.Seats[:1] }},
		{"блокировка истекла", func(f *fixture) { delete(f.locks.holders, 3) }},
		{"место держит другой покупатель", func(f *fixture) { f.locks.holders[3] = other }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := readyToCheckout()
			tt.prepare(f)

			_, err := f.service().Checkout(t.Context(), checkoutInput(1, 3))

			require.ErrorIs(t, err, domain.ErrLockExpired)
			assert.Equal(t, []error{err}, f.metrics.checkouts)
			assert.Zero(t, f.orders.calls)
			assert.True(t, f.idem.forgotten, "с тем же ключом можно попробовать снова")
			assert.Empty(t, f.events.events)
		})
	}
}

func TestCheckoutPurchaseFailed(t *testing.T) {
	f := readyToCheckout()
	f.orders.err = fmt.Errorf("buy tickets: %w", domain.ErrSeatTaken)

	_, err := f.service().Checkout(t.Context(), checkoutInput(1, 3))

	require.ErrorIs(t, err, domain.ErrSeatTaken)
	assert.True(t, f.idem.forgotten)
	assert.Nil(t, f.idem.saved)
	assert.Nil(t, f.sold.added)
	assert.Empty(t, f.events.events)
	assert.Equal(t, []error{err}, f.metrics.checkouts)
	assert.Zero(t, f.metrics.sold)
}

func TestCheckoutRedisFailuresAfterPurchase(t *testing.T) {
	f := readyToCheckout()
	f.sold.addErr = errRedisDown
	f.locks.releaseErr = errRedisDown
	f.top.err = errRedisDown
	f.events.err = errRedisDown
	f.idem.saveErr = errRedisDown

	order, err := f.service().Checkout(t.Context(), checkoutInput(1, 3))

	require.NoError(t, err, "билеты уже в базе, клиент получает заказ")
	assert.Equal(t, int32(42), order.ID)
	for _, msg := range []string{
		"sold seats update failed",
		"seat locks release failed",
		"top movies update failed",
		"seat event publish failed",
		"idempotency result save failed",
	} {
		assert.Contains(t, f.logs.String(), msg)
	}
	assert.Equal(t, []string{"sold_seats", "seat_locks", "top_movies", "seat_events", "idempotency"}, f.metrics.syncFailed)
	for _, op := range f.metrics.syncFailed {
		assert.Contains(t, f.logs.String(), "op="+op, "в логе та же метка, что в метрике")
	}
	assert.Equal(t, 2, f.metrics.sold)
}
