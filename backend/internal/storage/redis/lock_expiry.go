package redis

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/scripts"
)

const (
	notifyEventsParam = "notify-keyspace-events"
	expiryDedupWindow = 500 * time.Millisecond
)

func expiredChannel(db int) string {
	return fmt.Sprintf("__keyevent@%d__:expired", db)
}

func lockExpiredKey(sessionID, seatID int32) string {
	return fmt.Sprintf("lock_expired:%d:%d", sessionID, seatID)
}

// LockExpiry сообщает зрителям сеанса, что место освободилось, когда истекла его блокировка
type LockExpiry struct {
	rdb     *goredis.Client
	publish *goredis.Script
	log     *slog.Logger
}

func NewLockExpiry(rdb *goredis.Client, log *slog.Logger) *LockExpiry {
	return &LockExpiry{rdb: rdb, publish: goredis.NewScript(scripts.PublishExpired()), log: log}
}

// Listen работает, пока не отменён ctx. Redis не хранит уведомления: блокировки,
// истёкшие без слушателя, зрители увидят свободными, когда перечитают схему зала
func (e *LockExpiry) Listen(ctx context.Context) error {
	if err := e.enableNotifications(ctx); err != nil {
		e.log.WarnContext(ctx, "redis expiry notifications may be off, expired seat locks will go unannounced", slog.Any("error", err))
	}
	ps := e.rdb.Subscribe(ctx, expiredChannel(e.rdb.Options().DB))
	defer ps.Close()
	messages := ps.Channel()
	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-messages:
			if !ok {
				return errors.New("lock expiry subscription closed")
			}
			sessionID, seatID, ok := parseSeatLockKey(msg.Payload)
			if !ok {
				continue
			}
			if _, err := e.Publish(ctx, sessionID, seatID); err != nil && ctx.Err() == nil {
				e.log.WarnContext(ctx, "expired seat lock not announced",
					slog.Int("session_id", int(sessionID)), slog.Int("seat_id", int(seatID)), slog.Any("error", err))
			}
		}
	}
}

// Publish отправляет seat_released, если место не заблокировали снова, не продали и событие
// ещё не отправил другой инстанс. true — событие отправлено
func (e *LockExpiry) Publish(ctx context.Context, sessionID, seatID int32) (bool, error) {
	payload, err := encodeSeatEvent(domain.SeatEvent{Type: domain.EventSeatReleased, SessionID: sessionID, SeatIDs: []int32{seatID}})
	if err != nil {
		return false, err
	}
	keys := []string{seatLockKey(sessionID, seatID), soldKey(sessionID), lockExpiredKey(sessionID, seatID)}
	sent, err := e.publish.Run(ctx, e.rdb, keys,
		seatID, expiryDedupWindow.Milliseconds(), sessionEventsChannel(sessionID), payload).Int()
	if err != nil {
		return false, fmt.Errorf("announce expired lock of seat %d in session %d: %w", seatID, sessionID, err)
	}
	return sent == 1, nil
}

// по умолчанию Redis не сообщает об истечении ключей. в docker-compose флаги заданы при запуске,
// здесь они включаются для любого другого Redis, если тот разрешает CONFIG SET
func (e *LockExpiry) enableNotifications(ctx context.Context) error {
	params, err := e.rdb.ConfigGet(ctx, notifyEventsParam).Result()
	if err != nil {
		return fmt.Errorf("get %s: %w", notifyEventsParam, err)
	}
	current := params[notifyEventsParam]
	flags := withExpiredEvents(current)
	if flags == current {
		return nil
	}
	if err := e.rdb.ConfigSet(ctx, notifyEventsParam, flags).Err(); err != nil {
		return fmt.Errorf("set %s: %w", notifyEventsParam, err)
	}
	e.log.InfoContext(ctx, "redis expiry notifications enabled", slog.String("flags", flags))
	return nil
}

// E — события в каналы __keyevent@*__, x — истечение ключей, A включает x вместе с остальными
func withExpiredEvents(flags string) string {
	if !strings.Contains(flags, "E") {
		flags += "E"
	}
	if !strings.ContainsAny(flags, "xA") {
		flags += "x"
	}
	return flags
}

func parseSeatLockKey(key string) (sessionID, seatID int32, ok bool) {
	rest, ok := strings.CutPrefix(key, seatLockPrefix)
	if !ok {
		return 0, 0, false
	}
	rawSession, rawSeat, ok := strings.Cut(rest, ":")
	if !ok {
		return 0, 0, false
	}
	sessionID, err := parseID(rawSession)
	if err != nil || sessionID <= 0 {
		return 0, 0, false
	}
	seatID, err = parseID(rawSeat)
	if err != nil || seatID <= 0 {
		return 0, 0, false
	}
	return sessionID, seatID, true
}
