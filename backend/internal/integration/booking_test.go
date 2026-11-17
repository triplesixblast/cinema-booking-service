//go:build integration

package integration

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
)

// race запускает n вызовов fn одновременно и собирает их ошибки
func race(n int, fn func(i int) error) []error {
	errs := make([]error, n)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = fn(i)
		})
	}
	close(start)
	wg.Wait()
	return errs
}

func TestLockRace(t *testing.T) {
	svc := newBooking(time.Minute)

	t.Run("место достаётся одному", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 5)
		customers := newCustomers(t, 20)

		errs := race(len(customers), func(i int) error {
			_, err := svc.Lock(t.Context(), customers[i], sessionID, seats[:1])
			return err
		})

		winners := 0
		for _, err := range errs {
			if err == nil {
				winners++
				continue
			}
			require.ErrorIs(t, err, domain.ErrSeatLocked)
		}
		assert.Equal(t, 1, winners)
	})

	t.Run("корзина блокируется целиком или никак", func(t *testing.T) {
		// клиент i хочет места i и i+1, поэтому соседние корзины пересекаются
		const n = 20
		sessionID, seats := newSession(t, 3*time.Hour, n+1)
		customers := newCustomers(t, n)

		errs := race(n, func(i int) error {
			_, err := svc.Lock(t.Context(), customers[i], sessionID, seats[i:i+2])
			return err
		})

		winners := 0
		for i, err := range errs {
			got := seatStatuses(t, svc, sessionID, customers[i])
			mine := []domain.SeatStatus{got[seats[i]], got[seats[i+1]]}
			if err == nil {
				winners++
				assert.Equal(t, []domain.SeatStatus{domain.SeatMine, domain.SeatMine}, mine, "клиент %d", i)
				continue
			}
			require.ErrorIs(t, err, domain.ErrSeatLocked)
			assert.NotContains(t, mine, domain.SeatMine, "клиент %d держит часть корзины", i)
		}

		held := 0
		for _, status := range seatStatuses(t, svc, sessionID, 0) {
			if status == domain.SeatLocked {
				held++
			}
		}
		assert.Positive(t, winners)
		assert.Equal(t, 2*winners, held)
	})
}

// если до базы дошли две покупки одного места, например после сбоя Redis,
// вторую остановит уникальный индекс, и её заказ откатится целиком
func TestBuyRaceInDatabase(t *testing.T) {
	sessionID, seats := newSession(t, 3*time.Hour, 3)
	customers := newCustomers(t, 10)
	orders := postgres.NewOrders(db)

	// у всех общее среднее место
	errs := race(len(customers), func(i int) error {
		cart := seats[:2]
		if i%2 == 1 {
			cart = seats[1:]
		}
		_, err := orders.Buy(t.Context(), customers[i], sessionID, cart)
		return err
	})

	winners := 0
	for i, err := range errs {
		page, listErr := orders.ListByCustomer(t.Context(), customers[i], domain.ListQuery{Limit: 10})
		require.NoError(t, listErr)
		if err == nil {
			winners++
			assert.Equal(t, int64(1), page.Total)
			continue
		}
		require.ErrorIs(t, err, domain.ErrSeatTaken)
		assert.Zero(t, page.Total, "заказ проигравшего не откатился")
	}
	assert.Equal(t, 1, winners)

	sold, err := postgres.NewSeats(db).SoldSeatIDs(t.Context(), sessionID)
	require.NoError(t, err)
	assert.Len(t, sold, 2)
}

func TestLockExpiry(t *testing.T) {
	ctx := t.Context()
	short := newBooking(300 * time.Millisecond)
	normal := newBooking(time.Minute)
	sessionID, seats := newSession(t, 3*time.Hour, 2)
	alice, bob := newCustomer(t), newCustomer(t)

	_, err := short.Lock(ctx, alice, sessionID, seats)
	require.NoError(t, err)
	_, err = normal.Lock(ctx, bob, sessionID, seats[:1])
	require.ErrorIs(t, err, domain.ErrSeatLocked)

	require.Eventually(t, func() bool {
		_, ok, err := short.Cart(ctx, alice)
		return err == nil && !ok
	}, 5*time.Second, 20*time.Millisecond, "корзина не истекла")
	// места блокируются тем же скриптом и с тем же сроком, что и корзина
	got := seatStatuses(t, short, sessionID, alice)
	assert.Equal(t, domain.SeatFree, got[seats[0]])
	assert.Equal(t, domain.SeatFree, got[seats[1]])

	_, err = normal.Lock(ctx, bob, sessionID, seats[:1])
	require.NoError(t, err, "истёкшее место может взять другой")

	_, err = short.Checkout(ctx, checkoutInput(alice, sessionID, seats, newKey()))
	require.ErrorIs(t, err, domain.ErrLockExpired)
	_, err = normal.Checkout(ctx, checkoutInput(bob, sessionID, seats[:1], newKey()))
	require.NoError(t, err)

	assert.Zero(t, ordersCount(t, normal, alice))
	got = seatStatuses(t, normal, sessionID, alice)
	assert.Equal(t, domain.SeatSold, got[seats[0]])
	assert.Equal(t, domain.SeatFree, got[seats[1]])
}

func TestCheckoutIdempotency(t *testing.T) {
	svc := newBooking(time.Minute)

	t.Run("повтор возвращает тот же заказ", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 4)
		customer := newCustomer(t)
		_, err := svc.Lock(t.Context(), customer, sessionID, seats[:2])
		require.NoError(t, err)
		in := checkoutInput(customer, sessionID, seats[:2], newKey())

		first, err := svc.Checkout(t.Context(), in)
		require.NoError(t, err)
		again, err := svc.Checkout(t.Context(), in)
		require.NoError(t, err)
		assert.Equal(t, first.ID, again.ID)
		assert.Equal(t, int64(1), ordersCount(t, svc, customer))

		in.SeatIDs = seats[2:]
		_, err = svc.Checkout(t.Context(), in)
		require.ErrorIs(t, err, domain.ErrIdempotencyKeyReused)
	})

	t.Run("одновременные повторы создают один заказ", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 2)
		customer := newCustomer(t)
		_, err := svc.Lock(t.Context(), customer, sessionID, seats)
		require.NoError(t, err)
		in := checkoutInput(customer, sessionID, seats, newKey())

		orders := make([]domain.Order, 10)
		errs := race(len(orders), func(i int) error {
			var err error
			orders[i], err = svc.Checkout(t.Context(), in)
			return err
		})

		var orderID int32
		for i, err := range errs {
			if errors.Is(err, domain.ErrRequestInProgress) {
				continue
			}
			require.NoError(t, err)
			if orderID == 0 {
				orderID = orders[i].ID
			}
			assert.Equal(t, orderID, orders[i].ID)
		}
		assert.NotZero(t, orderID)
		assert.Equal(t, int64(1), ordersCount(t, svc, customer))
	})

	t.Run("после ошибки ключ можно прислать снова", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 1)
		customer := newCustomer(t)
		in := checkoutInput(customer, sessionID, seats, newKey())

		_, err := svc.Checkout(t.Context(), in)
		require.ErrorIs(t, err, domain.ErrLockExpired)

		_, err = svc.Lock(t.Context(), customer, sessionID, seats)
		require.NoError(t, err)
		order, err := svc.Checkout(t.Context(), in)
		require.NoError(t, err)
		assert.Equal(t, domain.OrderPaid, order.Status)
	})

	t.Run("новый ключ не продаёт места второй раз", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 1)
		customer := newCustomer(t)
		buy(t, svc, customer, sessionID, seats)

		_, err := svc.Checkout(t.Context(), checkoutInput(customer, sessionID, seats, newKey()))
		require.ErrorIs(t, err, domain.ErrLockExpired)
		_, err = svc.Lock(t.Context(), newCustomer(t), sessionID, seats)
		require.ErrorIs(t, err, domain.ErrSeatTaken)
		assert.Equal(t, int64(1), ordersCount(t, svc, customer))
	})
}

func TestRefund(t *testing.T) {
	svc := newBooking(time.Minute)

	t.Run("меньше чем за час до сеанса", func(t *testing.T) {
		sessionID, seats := newSession(t, 30*time.Minute, 2)
		customer := newCustomer(t)
		order := buy(t, svc, customer, sessionID, seats)

		_, err := svc.Refund(t.Context(), customer, order.ID)
		require.ErrorIs(t, err, domain.ErrRefundTooLate)

		page, err := svc.Orders(t.Context(), customer, domain.ListQuery{Limit: 10})
		require.NoError(t, err)
		require.Len(t, page.Items, 1)
		assert.Equal(t, domain.OrderPaid, page.Items[0].Status)
		got := seatStatuses(t, svc, sessionID, 0)
		assert.Equal(t, domain.SeatSold, got[seats[0]])
		assert.Equal(t, domain.SeatSold, got[seats[1]])
	})

	t.Run("возврат освобождает места", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 2)
		customer := newCustomer(t)
		order := buy(t, svc, customer, sessionID, seats)

		refunded, err := svc.Refund(t.Context(), customer, order.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.OrderRefunded, refunded.Status)
		for _, ticket := range refunded.Tickets {
			assert.Equal(t, domain.TicketRefunded, ticket.Status)
		}
		got := seatStatuses(t, svc, sessionID, 0)
		assert.Equal(t, domain.SeatFree, got[seats[0]])
		assert.Equal(t, domain.SeatFree, got[seats[1]])

		buy(t, svc, newCustomer(t), sessionID, seats)
	})

	t.Run("одновременный повторный возврат", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 1)
		customer := newCustomer(t)
		order := buy(t, svc, customer, sessionID, seats)

		errs := race(5, func(int) error {
			_, err := svc.Refund(t.Context(), customer, order.ID)
			return err
		})

		refunds := 0
		for _, err := range errs {
			if err == nil {
				refunds++
				continue
			}
			require.ErrorIs(t, err, domain.ErrOrderNotRefundable)
		}
		assert.Equal(t, 1, refunds)
	})
}
