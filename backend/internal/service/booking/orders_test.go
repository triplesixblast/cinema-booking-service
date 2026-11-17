package booking

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func TestOrders(t *testing.T) {
	f := newFixture()
	f.orders.page = domain.Page[domain.Order]{Items: []domain.Order{testOrder()}, Total: 3}
	q := domain.ListQuery{Limit: 1, Offset: 2}

	page, err := f.service().Orders(t.Context(), me, q)

	require.NoError(t, err)
	assert.Equal(t, int64(3), page.Total)
	assert.Equal(t, me, f.orders.customer)
	assert.Equal(t, q, f.orders.listQuery)
}

func TestRefund(t *testing.T) {
	f := newFixture()
	f.orders.order = testOrder()

	order, err := f.service().Refund(t.Context(), me, 42)

	require.NoError(t, err)
	assert.Equal(t, domain.OrderRefunded, order.Status)
	assert.Equal(t, int32(42), f.orders.refunded)
	assert.Equal(t, []int32{1, 3}, f.sold.removed)
	assert.Equal(t, movieID, f.top.movie)
	assert.Equal(t, -2, f.top.tickets)
	assert.Equal(t, "2026-11-13", f.top.day.Format(time.DateOnly), "вычитаем из дня покупки по Москве")
	assert.Equal(t, []domain.SeatEvent{{Type: domain.EventSeatReleased, SessionID: 7, SeatIDs: []int32{1, 3}}}, f.events.events)
	assert.Equal(t, 2, f.metrics.refunded)
}

func TestRefundRejected(t *testing.T) {
	tests := []struct {
		name      string
		customer  int32
		orderID   int32
		refundErr error
		wantErr   error
	}{
		{"заказа нет", me, 99, nil, domain.ErrNotFound},
		{"чужой заказ", other, 42, nil, domain.ErrNotFound},
		{"до сеанса меньше часа", me, 42, fmt.Errorf("refund order 42: %w", domain.ErrRefundTooLate), domain.ErrRefundTooLate},
		{"уже возвращён", me, 42, fmt.Errorf("refund order 42: %w", domain.ErrOrderNotRefundable), domain.ErrOrderNotRefundable},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			f.orders.order = testOrder()
			f.orders.refundErr = tt.refundErr

			_, err := f.service().Refund(t.Context(), tt.customer, tt.orderID)

			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, f.sold.removed)
			assert.Zero(t, f.top.tickets)
			assert.Empty(t, f.events.events)
			assert.Zero(t, f.metrics.refunded)
		})
	}

	f := newFixture()
	f.orders.order = testOrder()
	_, _ = f.service().Refund(t.Context(), other, 42)
	assert.Zero(t, f.orders.refunded, "чужой заказ до процедуры не доходит")
}

func TestRefundRedisFailures(t *testing.T) {
	f := newFixture()
	f.orders.order = testOrder()
	f.sold.removeErr = errRedisDown
	f.top.err = errRedisDown
	f.events.err = errRedisDown

	order, err := f.service().Refund(t.Context(), me, 42)

	require.NoError(t, err, "возврат уже в базе")
	assert.Equal(t, domain.OrderRefunded, order.Status)
	for _, msg := range []string{"sold seats update failed", "top movies update failed", "seat event publish failed"} {
		assert.Contains(t, f.logs.String(), msg)
	}
	assert.Equal(t, []string{"sold_seats", "top_movies", "seat_events"}, f.metrics.syncFailed)
}
