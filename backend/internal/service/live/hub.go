package live

import (
	"log/slog"
	"sync"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

// очередь событий у клиента. кто отстал сильнее, того хаб отключает, чтобы не ждать:
// браузер переподключится сам и перечитает схему зала
const clientBuffer = 32

type subscriber struct {
	sessionID int32
	events    chan domain.SeatEvent
}

// Hub раздаёт события схемы зала клиентам, которые на неё смотрят
type Hub struct {
	log  *slog.Logger
	mu   sync.Mutex
	subs map[int32]map[*subscriber]struct{}
}

func NewHub(log *slog.Logger) *Hub {
	return &Hub{log: log, subs: make(map[int32]map[*subscriber]struct{})}
}

// Subscribe возвращает события сеанса и функцию отписки.
// канал закрывается после отписки или если клиент не успевает забирать события
func (h *Hub) Subscribe(sessionID int32) (<-chan domain.SeatEvent, func()) {
	sub := &subscriber{sessionID: sessionID, events: make(chan domain.SeatEvent, clientBuffer)}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.subs[sessionID] == nil {
		h.subs[sessionID] = make(map[*subscriber]struct{})
	}
	h.subs[sessionID][sub] = struct{}{}
	return sub.events, func() { h.remove(sub) }
}

func (h *Hub) Clients() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, subs := range h.subs {
		n += len(subs)
	}
	return n
}

// Dispatch никогда не ждёт клиентов
func (h *Hub) Dispatch(ev domain.SeatEvent) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for sub := range h.subs[ev.SessionID] {
		select {
		case sub.events <- ev:
		default:
			h.removeLocked(sub)
			h.log.Warn("slow seat map client disconnected", slog.Int("session_id", int(ev.SessionID)))
		}
	}
}

func (h *Hub) remove(sub *subscriber) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.removeLocked(sub)
}

func (h *Hub) removeLocked(sub *subscriber) {
	subs := h.subs[sub.sessionID]
	if _, ok := subs[sub]; !ok {
		return
	}
	delete(subs, sub)
	if len(subs) == 0 {
		delete(h.subs, sub.sessionID)
	}
	close(sub.events)
}
