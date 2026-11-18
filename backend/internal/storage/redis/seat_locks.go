package redis

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/scripts"
)

const (
	lockOwnerPrefix  = "customer:"
	cartSessionField = "session"
	seatLockPrefix   = "seat_lock:"
)

func seatLockKey(sessionID, seatID int32) string {
	return fmt.Sprintf(seatLockPrefix+"%d:%d", sessionID, seatID)
}

func cartKey(customerID int32) string {
	return fmt.Sprintf("checkout:%d", customerID)
}

func lockOwner(customerID int32) string {
	return lockOwnerPrefix + strconv.Itoa(int(customerID))
}

type SeatLocks struct {
	rdb     *goredis.Client
	lock    *goredis.Script
	release *goredis.Script
}

func NewSeatLocks(rdb *goredis.Client) *SeatLocks {
	return &SeatLocks{
		rdb:     rdb,
		lock:    goredis.NewScript(scripts.LockSeats()),
		release: goredis.NewScript(scripts.ReleaseSeats()),
	}
}

func (l *SeatLocks) Lock(ctx context.Context, customerID int32, cart domain.Cart, ttl time.Duration) (domain.LockOutcome, error) {
	keys := make([]string, 0, len(cart.Seats)+1)
	keys = append(keys, cartKey(customerID))
	args := make([]any, 0, 3+2*len(cart.Seats))
	args = append(args, lockOwner(customerID), ttl.Milliseconds(), cart.SessionID)
	for _, s := range cart.Seats {
		keys = append(keys, seatLockKey(cart.SessionID, s.SeatID))
		args = append(args, s.SeatID)
	}
	for _, s := range cart.Seats {
		args = append(args, s.Price.StringFixed(2))
	}

	reply, err := l.lock.Run(ctx, l.rdb, keys, args...).Slice()
	if err != nil {
		return domain.LockOutcome{}, fmt.Errorf("lock seats of session %d: %w", cart.SessionID, err)
	}
	out, err := parseLockReply(reply)
	if err != nil {
		return domain.LockOutcome{}, fmt.Errorf("lock seats of session %d: %w", cart.SessionID, err)
	}
	return out, nil
}

func (l *SeatLocks) Release(ctx context.Context, customerID, sessionID int32) ([]int32, error) {
	reply, err := l.release.Run(ctx, l.rdb, []string{cartKey(customerID)}, lockOwner(customerID), sessionID).Slice()
	if err != nil {
		return nil, fmt.Errorf("release seats of session %d: %w", sessionID, err)
	}
	released, err := parseIDs(reply)
	if err != nil {
		return nil, fmt.Errorf("release seats of session %d: %w", sessionID, err)
	}
	return released, nil
}

func (l *SeatLocks) Cart(ctx context.Context, customerID int32) (domain.Cart, bool, error) {
	key := cartKey(customerID)
	var (
		fields *goredis.MapStringStringCmd
		ttl    *goredis.DurationCmd
	)
	_, err := l.rdb.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		fields = p.HGetAll(ctx, key)
		ttl = p.PTTL(ctx, key)
		return nil
	})
	if err != nil {
		return domain.Cart{}, false, fmt.Errorf("get cart of customer %d: %w", customerID, err)
	}
	if len(fields.Val()) == 0 || ttl.Val() <= 0 {
		return domain.Cart{}, false, nil
	}
	cart, err := decodeCart(fields.Val())
	if err != nil {
		return domain.Cart{}, false, fmt.Errorf("decode cart of customer %d: %w", customerID, err)
	}
	cart.ExpiresAt = time.Now().Add(ttl.Val())
	return cart, true, nil
}

func (l *SeatLocks) Holders(ctx context.Context, sessionID int32, seatIDs []int32) (map[int32]int32, error) {
	holders := make(map[int32]int32)
	if len(seatIDs) == 0 {
		return holders, nil
	}
	keys := make([]string, len(seatIDs))
	for i, id := range seatIDs {
		keys[i] = seatLockKey(sessionID, id)
	}
	values, err := l.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, fmt.Errorf("get seat locks of session %d: %w", sessionID, err)
	}
	for i, v := range values {
		owner, ok := v.(string)
		if !ok {
			continue
		}
		customerID, err := parseOwner(owner)
		if err != nil {
			return nil, fmt.Errorf("seat lock %s: %w", keys[i], err)
		}
		holders[seatIDs[i]] = customerID
	}
	return holders, nil
}

func parseLockReply(reply []any) (domain.LockOutcome, error) {
	if len(reply) == 0 {
		return domain.LockOutcome{}, errors.New("empty script reply")
	}
	status, ok := reply[0].(int64)
	switch {
	case ok && status == 0 && len(reply) == 2:
		taken, err := parseIDs(reply[1])
		return domain.LockOutcome{Taken: taken}, err
	case ok && status == 1 && len(reply) == 4:
		r := [4]any(reply)
		var out domain.LockOutcome
		var errs [3]error
		out.ReleasedSession, errs[0] = parseIDValue(r[1])
		out.Released, errs[1] = parseIDs(r[2])
		out.Locked, errs[2] = parseIDs(r[3])
		return out, errors.Join(errs[:]...)
	default:
		return domain.LockOutcome{}, fmt.Errorf("unexpected script reply %v", reply)
	}
}

func decodeCart(fields map[string]string) (domain.Cart, error) {
	var (
		cart domain.Cart
		errs []error
	)
	for field, value := range fields {
		if field == cartSessionField {
			id, err := parseID(value)
			if err != nil {
				errs = append(errs, fmt.Errorf("session: %w", err))
			}
			cart.SessionID = id
			continue
		}
		seatID, err := parseID(field)
		if err != nil {
			errs = append(errs, fmt.Errorf("seat %q: %w", field, err))
			continue
		}
		price, err := decimal.NewFromString(value)
		if err != nil {
			errs = append(errs, fmt.Errorf("price of seat %d: %w", seatID, err))
			continue
		}
		cart.Seats = append(cart.Seats, domain.CartSeat{SeatID: seatID, Price: price})
	}
	if cart.SessionID == 0 {
		errs = append(errs, errors.New("session: missing"))
	}
	slices.SortFunc(cart.Seats, func(a, b domain.CartSeat) int { return cmp.Compare(a.SeatID, b.SeatID) })
	return cart, errors.Join(errs...)
}

func parseOwner(owner string) (int32, error) {
	raw, ok := strings.CutPrefix(owner, lockOwnerPrefix)
	if !ok {
		return 0, fmt.Errorf("unexpected owner %q", owner)
	}
	return parseID(raw)
}

func parseIDs(v any) ([]int32, error) {
	items, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("expected array, got %T", v)
	}
	ids := make([]int32, len(items))
	for i, item := range items {
		id, err := parseIDValue(item)
		if err != nil {
			return nil, err
		}
		ids[i] = id
	}
	return ids, nil
}

func parseIDValue(v any) (int32, error) {
	s, ok := v.(string)
	if !ok {
		return 0, fmt.Errorf("expected string id, got %T", v)
	}
	return parseID(s)
}

func parseID(s string) (int32, error) {
	id, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("parse id %q: %w", s, err)
	}
	return int32(id), nil
}
