//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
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

func TestExpiredLockReleasesSeats(t *testing.T) {
	const expiredChannel = "__keyevent@0__:expired"
	// два слушателя, как у двух инстансов сервера
	for range 2 {
		listen(t, redis.NewLockExpiry(rdb, discard).Listen)
	}
	require.Eventually(t, func() bool {
		subs, err := rdb.PubSubNumSub(t.Context(), expiredChannel).Result()
		return err == nil && subs[expiredChannel] == 2
	}, 5*time.Second, 10*time.Millisecond, "слушатели не подписались")

	sessionID, seats := newSession(t, 3*time.Hour, 2)
	events := sessionEvents(t, sessionID)
	_, err := newBooking(300*time.Millisecond).Lock(t.Context(), newCustomer(t), sessionID, seats)
	require.NoError(t, err)
	require.Equal(t, domain.SeatEvent{Type: domain.EventSeatLocked, SessionID: sessionID, SeatIDs: seats}, nextEvent(t, events))

	var released []int32
	for range seats {
		ev := nextEvent(t, events)
		require.Equal(t, domain.EventSeatReleased, ev.Type)
		released = append(released, ev.SeatIDs...)
	}
	assert.ElementsMatch(t, seats, released)

	select {
	case msg := <-events:
		t.Errorf("лишнее событие: %s", msg.Payload)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestExpiredLockPublish(t *testing.T) {
	svc := newBooking(time.Minute)
	expiry := redis.NewLockExpiry(rdb, discard)
	publish := func(t *testing.T, sessionID, seatID int32) bool {
		t.Helper()
		sent, err := expiry.Publish(t.Context(), sessionID, seatID)
		require.NoError(t, err)
		return sent
	}

	t.Run("событие отправляет один инстанс", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 1)

		assert.True(t, publish(t, sessionID, seats[0]))
		assert.False(t, publish(t, sessionID, seats[0]), "второй инстанс отправил событие ещё раз")

		// метка живёт меньше любой блокировки, поэтому следующее истечение того же места не потеряется
		assert.Eventually(t, func() bool {
			sent, err := expiry.Publish(t.Context(), sessionID, seats[0])
			return err == nil && sent
		}, 2*time.Second, 50*time.Millisecond)
	})

	t.Run("место снова заблокировано", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 1)
		_, err := svc.Lock(t.Context(), newCustomer(t), sessionID, seats)
		require.NoError(t, err)

		assert.False(t, publish(t, sessionID, seats[0]))
	})

	// так бывает, если после оплаты Redis не ответил и блокировки истекли сами
	t.Run("место продано", func(t *testing.T) {
		sessionID, seats := newSession(t, 3*time.Hour, 1)
		buy(t, svc, newCustomer(t), sessionID, seats)

		assert.False(t, publish(t, sessionID, seats[0]))
	})
}

// listen запускает слушателя до конца теста
func listen(t *testing.T, run func(context.Context) error) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- run(t.Context()) }()
	t.Cleanup(func() { assert.NoError(t, <-done) })
}

// sessionEvents подписывается на канал сеанса напрямую. Receive ждёт подтверждения подписки,
// поэтому события, отправленные после возврата, не потеряются
func sessionEvents(t *testing.T, sessionID int32) <-chan *goredis.Message {
	t.Helper()
	ps := rdb.Subscribe(t.Context(), fmt.Sprintf("session:%d:events", sessionID))
	t.Cleanup(func() { _ = ps.Close() })
	_, err := ps.Receive(t.Context())
	require.NoError(t, err)
	return ps.Channel()
}

func nextEvent(t *testing.T, messages <-chan *goredis.Message) domain.SeatEvent {
	t.Helper()
	select {
	case msg := <-messages:
		var ev struct {
			Type      domain.SeatEventType `json:"type"`
			SessionID int32                `json:"session_id"`
			SeatIDs   []int32              `json:"seat_ids"`
		}
		require.NoError(t, json.Unmarshal([]byte(msg.Payload), &ev))
		return domain.SeatEvent(ev)
	case <-time.After(5 * time.Second):
		t.Fatal("событие не пришло")
		return domain.SeatEvent{}
	}
}
