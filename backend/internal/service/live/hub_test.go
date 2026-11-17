package live

import (
	"log/slog"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func newTestHub() *Hub { return NewHub(slog.New(slog.DiscardHandler)) }

func event(sessionID, seatID int32) domain.SeatEvent {
	return domain.SeatEvent{Type: domain.EventSeatLocked, SessionID: sessionID, SeatIDs: []int32{seatID}}
}

// drain забирает всё, что уже лежит в канале, и говорит, закрыт ли он
func drain(ch <-chan domain.SeatEvent) (events []domain.SeatEvent, closed bool) {
	for {
		select {
		case ev, ok := <-ch:
			if !ok {
				return events, true
			}
			events = append(events, ev)
		default:
			return events, false
		}
	}
}

func TestDispatchGoesToSessionSubscribers(t *testing.T) {
	hub := newTestHub()
	first, unsubFirst := hub.Subscribe(1)
	defer unsubFirst()
	second, unsubSecond := hub.Subscribe(1)
	defer unsubSecond()
	other, unsubOther := hub.Subscribe(2)
	defer unsubOther()

	hub.Dispatch(event(1, 10))

	for _, ch := range []<-chan domain.SeatEvent{first, second} {
		got, closed := drain(ch)
		assert.Equal(t, []domain.SeatEvent{event(1, 10)}, got)
		assert.False(t, closed)
	}
	got, _ := drain(other)
	assert.Empty(t, got)
}

func TestClients(t *testing.T) {
	hub := newTestHub()
	_, unsubFirst := hub.Subscribe(1)
	_, unsubSecond := hub.Subscribe(1)
	_, unsubOther := hub.Subscribe(2)
	assert.Equal(t, 3, hub.Clients())

	unsubFirst()
	unsubFirst()
	assert.Equal(t, 2, hub.Clients(), "повторная отписка ничего не меняет")
	unsubSecond()
	unsubOther()
	assert.Zero(t, hub.Clients())
}

func TestSlowSubscriberIsDisconnected(t *testing.T) {
	hub := newTestHub()
	slow, unsubSlow := hub.Subscribe(1)
	defer unsubSlow()
	fast, unsubFast := hub.Subscribe(1)
	defer unsubFast()

	for i := range clientBuffer {
		hub.Dispatch(event(1, int32(i)))
	}
	got, _ := drain(fast)
	require.Len(t, got, clientBuffer)

	hub.Dispatch(event(1, 100))

	got, closed := drain(slow)
	assert.Len(t, got, clientBuffer, "накопленное клиент ещё дочитает")
	assert.True(t, closed)
	got, closed = drain(fast)
	assert.Equal(t, []domain.SeatEvent{event(1, 100)}, got)
	assert.False(t, closed)
}

func TestUnsubscribe(t *testing.T) {
	t.Run("канал закрывается, повтор ничего не ломает", func(t *testing.T) {
		hub := newTestHub()
		ch, unsubscribe := hub.Subscribe(1)

		unsubscribe()
		unsubscribe()
		hub.Dispatch(event(1, 1))

		_, closed := drain(ch)
		assert.True(t, closed)
		assert.Empty(t, hub.subs, "пустые сеансы не копятся")
	})

	t.Run("после отключения за отставание", func(t *testing.T) {
		hub := newTestHub()
		_, unsubscribe := hub.Subscribe(1)
		for i := range clientBuffer + 1 {
			hub.Dispatch(event(1, int32(i)))
		}

		assert.NotPanics(t, unsubscribe)
	})
}

// смысл теста в запуске с -race
func TestHubConcurrentUse(t *testing.T) {
	hub := newTestHub()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			for j := range 200 {
				ch, unsubscribe := hub.Subscribe(int32(i % 2))
				hub.Dispatch(event(int32(j%2), int32(j)))
				drain(ch)
				unsubscribe()
			}
		})
	}
	wg.Wait()
	assert.Empty(t, hub.subs)
}
