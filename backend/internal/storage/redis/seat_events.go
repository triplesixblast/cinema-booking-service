package redis

import (
	"context"
	"encoding/json"
	"fmt"

	goredis "github.com/redis/go-redis/v9"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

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
