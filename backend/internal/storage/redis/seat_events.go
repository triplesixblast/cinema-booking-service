package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	goredis "github.com/redis/go-redis/v9"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const seatEventsPattern = "session:*:events"

func sessionEventsChannel(sessionID int32) string {
	return fmt.Sprintf("session:%d:events", sessionID)
}

type seatEventMessage struct {
	Type      domain.SeatEventType `json:"type"`
	SessionID int32                `json:"session_id"`
	SeatIDs   []int32              `json:"seat_ids"`
}

// SeatEvents публикует изменения схемы зала в канал session:{id}:events
type SeatEvents struct {
	rdb *goredis.Client
}

func NewSeatEvents(rdb *goredis.Client) *SeatEvents {
	return &SeatEvents{rdb: rdb}
}

func (p *SeatEvents) Publish(ctx context.Context, ev domain.SeatEvent) error {
	payload, err := encodeSeatEvent(ev)
	if err != nil {
		return err
	}
	if err := p.rdb.Publish(ctx, sessionEventsChannel(ev.SessionID), payload).Err(); err != nil {
		return fmt.Errorf("publish %s for session %d: %w", ev.Type, ev.SessionID, err)
	}
	return nil
}

func encodeSeatEvent(ev domain.SeatEvent) ([]byte, error) {
	payload, err := json.Marshal(seatEventMessage{Type: ev.Type, SessionID: ev.SessionID, SeatIDs: ev.SeatIDs})
	if err != nil {
		return nil, fmt.Errorf("encode %s event: %w", ev.Type, err)
	}
	return payload, nil
}

func decodeSeatEvent(payload string) (domain.SeatEvent, error) {
	var m seatEventMessage
	if err := json.Unmarshal([]byte(payload), &m); err != nil {
		return domain.SeatEvent{}, fmt.Errorf("decode seat event: %w", err)
	}
	switch m.Type {
	case domain.EventSeatLocked, domain.EventSeatReleased, domain.EventSeatSold:
	default:
		return domain.SeatEvent{}, fmt.Errorf("unknown seat event type %q", m.Type)
	}
	if m.SessionID <= 0 {
		return domain.SeatEvent{}, fmt.Errorf("seat event without session: %s", payload)
	}
	return domain.SeatEvent{Type: m.Type, SessionID: m.SessionID, SeatIDs: m.SeatIDs}, nil
}

// SeatEventListener получает события всех сеансов одной подпиской на процесс
type SeatEventListener struct {
	rdb *goredis.Client
	log *slog.Logger
}

func NewSeatEventListener(rdb *goredis.Client, log *slog.Logger) *SeatEventListener {
	return &SeatEventListener{rdb: rdb, log: log}
}

// Listen передаёт события в handle, пока не отменён ctx. после обрыва связи go-redis
// подписывается заново сам, но события, отправленные за это время, теряются
func (l *SeatEventListener) Listen(ctx context.Context, handle func(domain.SeatEvent)) error {
	ps := l.rdb.PSubscribe(ctx, seatEventsPattern)
	defer ps.Close()
	messages := ps.Channel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-messages:
			if !ok {
				return errors.New("seat events subscription closed")
			}
			ev, err := decodeSeatEvent(msg.Payload)
			if err != nil {
				l.log.WarnContext(ctx, "seat event skipped", slog.String("channel", msg.Channel), slog.Any("error", err))
				continue
			}
			handle(ev)
		}
	}
}
