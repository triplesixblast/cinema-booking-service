package httpapi

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	seatEventsPath = "/sessions/:id/events"
	// после отключения за отставание или рестарта сервера схема должна ожить быстро
	reconnectDelay = time.Second
)

var heartbeatFrame = []byte(": ping\n\n")

type SeatFeed interface {
	Subscribe(sessionID int32) (<-chan domain.SeatEvent, func())
}

type liveHandler struct {
	sessions  SessionService
	feed      SeatFeed
	heartbeat time.Duration
	stop      <-chan struct{}
}

func (h *liveHandler) routes(g *echo.Group) {
	g.GET(seatEventsPath, h.events)
}

type seatEventResponse struct {
	SessionID int32   `json:"session_id"`
	SeatIDs   []int32 `json:"seat_ids"`
}

// events — изменения схемы зала по SSE. пропущенные события не повторяются,
// поэтому после каждого подключения клиент заново читает схему
func (h *liveHandler) events(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if _, err := h.sessions.Session(ctx, id); err != nil {
		return err
	}
	events, unsubscribe := h.feed.Subscribe(id)
	defer unsubscribe()

	w := c.Response()
	w.Header().Set(echo.HeaderContentType, "text/event-stream")
	w.Header().Set(echo.HeaderCacheControl, "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // иначе nginx копит поток в буфере
	w.WriteHeader(http.StatusOK)
	rc := http.NewResponseController(w)
	if !writeFrame(w, rc, fmt.Appendf(nil, "retry: %d\n\n", reconnectDelay.Milliseconds())) {
		return nil
	}

	heartbeat := time.NewTicker(h.heartbeat)
	defer heartbeat.Stop()
	for {
		var frame []byte
		select {
		case <-ctx.Done():
			return nil
		case <-h.stop:
			return nil
		case ev, ok := <-events:
			if !ok {
				return nil // хаб отключил отставшего клиента
			}
			if frame, err = seatEventFrame(ev); err != nil {
				return err
			}
		case <-heartbeat.C:
			frame = heartbeatFrame
		}
		if !writeFrame(w, rc, frame) {
			return nil
		}
	}
}

func seatEventFrame(ev domain.SeatEvent) ([]byte, error) {
	data, err := json.Marshal(seatEventResponse{SessionID: ev.SessionID, SeatIDs: ev.SeatIDs})
	if err != nil {
		return nil, fmt.Errorf("encode %s event: %w", ev.Type, err)
	}
	return fmt.Appendf(nil, "event: %s\ndata: %s\n\n", ev.Type, data), nil
}

// writeFrame сразу отправляет кадр клиенту. false — клиент ушёл
func writeFrame(w io.Writer, rc *http.ResponseController, frame []byte) bool {
	if _, err := w.Write(frame); err != nil {
		return false
	}
	return rc.Flush() == nil
}
