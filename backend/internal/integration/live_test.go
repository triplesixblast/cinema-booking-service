//go:build integration

package integration

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/live"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/redis"
)

func TestSeatLockedEventReachesSubscribers(t *testing.T) {
	hub := live.NewHub(discard)
	ctx, cancel := context.WithCancel(t.Context())
	listened := make(chan error, 1)
	go func() { listened <- redis.NewSeatEventListener(rdb, discard).Listen(ctx, hub.Dispatch) }()
	defer func() {
		cancel()
		require.NoError(t, <-listened)
	}()

	// PSUBSCRIBE асинхронный: событие, отправленное до подписки, потеряется
	require.Eventually(t, func() bool {
		n, err := rdb.PubSubNumPat(ctx).Result()
		return err == nil && n > 0
	}, 5*time.Second, 10*time.Millisecond, "подписка не появилась")

	sessionID, seats := newSession(t, 3*time.Hour, 3)
	otherID, _ := newSession(t, 3*time.Hour, 1)
	events, unsubscribe := hub.Subscribe(sessionID)
	defer unsubscribe()
	other, unsubscribeOther := hub.Subscribe(otherID)
	defer unsubscribeOther()

	_, err := newBooking(time.Minute).Lock(ctx, newCustomer(t), sessionID, seats[:2])
	require.NoError(t, err)

	select {
	case ev := <-events:
		assert.Equal(t, domain.SeatEvent{Type: domain.EventSeatLocked, SessionID: sessionID, SeatIDs: seats[:2]}, ev)
	case <-time.After(5 * time.Second):
		t.Fatal("событие seat_locked не пришло")
	}
	assert.Empty(t, other, "событие ушло зрителям другого сеанса")
}
