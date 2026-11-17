//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/redis"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/worker"
)

func TestSoldSync(t *testing.T) {
	svc := newBooking(time.Minute)
	orders := postgres.NewOrders(db)
	sold := redis.NewSoldSeats(rdb)
	sync := worker.NewSoldSync(postgres.NewSessions(db), postgres.NewSeats(db), sold, discard)

	t.Run("кэш догоняет базу", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 3)
		paid := buy(t, svc, newCustomer(t), sessionID, seats[:1])

		// покупка и возврат прошли мимо Redis, как будто он не ответил
		_, err := orders.Buy(t.Context(), newCustomer(t), sessionID, seats[1:2])
		require.NoError(t, err)
		_, err = orders.Refund(t.Context(), paid.ID)
		require.NoError(t, err)
		stale := seatStatuses(t, svc, sessionID, 0)
		require.Equal(t, domain.SeatSold, stale[seats[0]])
		require.Equal(t, domain.SeatFree, stale[seats[1]])

		require.NoError(t, sync.Run(t.Context()))

		got := seatStatuses(t, svc, sessionID, 0)
		assert.Equal(t, domain.SeatFree, got[seats[0]])
		assert.Equal(t, domain.SeatSold, got[seats[1]])
		assert.Equal(t, domain.SeatFree, got[seats[2]])
	})

	t.Run("сеанс не в кэше", func(t *testing.T) {
		sessionID, _ := newSession(t, 3*time.Hour, 1)

		require.NoError(t, sync.Run(t.Context()))

		_, cached, err := sold.Get(t.Context(), sessionID)
		require.NoError(t, err)
		assert.False(t, cached, "сверка не заполняет кэш")
	})
}

func TestSoldReconcileKeepsConcurrentPurchase(t *testing.T) {
	ctx := t.Context()
	sessionID, seats := newSession(t, 3*time.Hour, 2)
	sold := redis.NewSoldSeats(rdb)
	// в кэше нет проданного seats[0]: после его покупки Redis не ответил
	require.NoError(t, sold.Set(ctx, sessionID, nil))

	fixed, err := sold.Reconcile(ctx, sessionID, func(ctx context.Context) ([]int32, error) {
		// база уже прочитана, и тут прошла покупка seats[1], которая сразу попала в кэш
		require.NoError(t, sold.Add(ctx, sessionID, seats[1:]))
		return seats[:1], nil
	})

	require.NoError(t, err)
	assert.False(t, fixed)
	cached, _, err := sold.Get(ctx, sessionID)
	require.NoError(t, err)
	assert.Equal(t, seats[1:], cached, "сверка не затёрла свежую покупку, seats[0] исправит следующий запуск")
}

func TestMovieRevenueRefresh(t *testing.T) {
	ctx := t.Context()
	revenue := postgres.NewMovieRevenue(db)
	refresh := func(ctx context.Context) bool {
		t.Helper()
		refreshed, err := revenue.Refresh(ctx)
		require.NoError(t, err)
		return refreshed
	}
	ticketsSold := func() int64 {
		t.Helper()
		var n int64
		require.NoError(t, pool.QueryRow(ctx, "SELECT tickets_sold FROM movie_revenue WHERE id = $1", movieID).Scan(&n))
		return n
	}

	require.True(t, refresh(ctx))
	before := ticketsSold()
	sessionID, seats := newSession(t, 3*time.Hour, 2)
	_, err := postgres.NewOrders(db).Buy(ctx, newCustomer(t), sessionID, seats)
	require.NoError(t, err)
	assert.Equal(t, before, ticketsSold(), "представление меняется только при обновлении")

	require.True(t, refresh(ctx))
	assert.Equal(t, before+2, ticketsSold())

	err = db.WithTx(ctx, func(txCtx context.Context) error {
		require.True(t, refresh(txCtx))
		// блокировка держится до конца этой транзакции, и второй инстанс её не ждёт
		assert.False(t, refresh(ctx))
		return nil
	})
	require.NoError(t, err)
}
