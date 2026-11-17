package redis

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/triplesixblast/cinema-booking-service/backend/scripts"
)

const (
	soldSentinel = "-"
	soldTTL      = time.Hour
)

func soldKey(sessionID int32) string {
	return fmt.Sprintf("session:%d:sold", sessionID)
}

type SoldSeats struct {
	rdb *goredis.Client
	add *goredis.Script
}

func NewSoldSeats(rdb *goredis.Client) *SoldSeats {
	return &SoldSeats{rdb: rdb, add: goredis.NewScript(scripts.AddSold())}
}

// Get возвращает false, если множества нет в кэше
func (c *SoldSeats) Get(ctx context.Context, sessionID int32) ([]int32, bool, error) {
	members, err := c.rdb.SMembers(ctx, soldKey(sessionID)).Result()
	if err != nil {
		return nil, false, fmt.Errorf("get sold seats of session %d: %w", sessionID, err)
	}
	if len(members) == 0 {
		return nil, false, nil
	}
	ids, err := decodeSold(members)
	if err != nil {
		return nil, false, fmt.Errorf("decode sold seats of session %d: %w", sessionID, err)
	}
	return ids, true, nil
}

// Set собирает множество заново
func (c *SoldSeats) Set(ctx context.Context, sessionID int32, seatIDs []int32) error {
	_, err := c.rdb.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		replaceSold(ctx, p, soldKey(sessionID), seatIDs)
		return nil
	})
	if err != nil {
		return fmt.Errorf("set sold seats of session %d: %w", sessionID, err)
	}
	return nil
}

// Reconcile сверяет множество с тем, что вернёт load, и исправляет его. множество, которого нет
// в кэше. если покупка или возврат изменили его, пока шла сверка, оно не трогается:
// иначе старые данные затёрли бы свежее место.
func (c *SoldSeats) Reconcile(ctx context.Context, sessionID int32, load func(context.Context) ([]int32, error)) (bool, error) {
	key := soldKey(sessionID)
	fixed := false
	err := c.rdb.Watch(ctx, func(tx *goredis.Tx) error {
		members, err := tx.SMembers(ctx, key).Result()
		if err != nil || len(members) == 0 {
			return err
		}
		cached, err := decodeSold(members)
		if err != nil {
			return err
		}
		fresh, err := load(ctx)
		if err != nil {
			return err
		}
		if sameSeats(cached, fresh) {
			return nil
		}
		_, err = tx.TxPipelined(ctx, func(p goredis.Pipeliner) error {
			replaceSold(ctx, p, key, fresh)
			return nil
		})
		fixed = err == nil
		return err
	}, key)
	switch {
	case errors.Is(err, goredis.TxFailedErr):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("reconcile sold seats of session %d: %w", sessionID, err)
	}
	return fixed, nil
}

func replaceSold(ctx context.Context, p goredis.Pipeliner, key string, seatIDs []int32) {
	members := make([]any, 0, len(seatIDs)+1)
	members = append(members, soldSentinel)
	for _, id := range seatIDs {
		members = append(members, id)
	}
	p.Del(ctx, key)
	p.SAdd(ctx, key, members...)
	p.Expire(ctx, key, soldTTL)
}

func sameSeats(a, b []int32) bool {
	return slices.Equal(slices.Sorted(slices.Values(a)), slices.Sorted(slices.Values(b)))
}

func (c *SoldSeats) Add(ctx context.Context, sessionID int32, seatIDs []int32) error {
	if len(seatIDs) == 0 {
		return nil
	}
	args := make([]any, len(seatIDs))
	for i, id := range seatIDs {
		args[i] = id
	}
	if err := c.add.Run(ctx, c.rdb, []string{soldKey(sessionID)}, args...).Err(); err != nil {
		return fmt.Errorf("add sold seats of session %d: %w", sessionID, err)
	}
	return nil
}

// Remove не создаёт множество, если его нет в кэше
func (c *SoldSeats) Remove(ctx context.Context, sessionID int32, seatIDs []int32) error {
	if len(seatIDs) == 0 {
		return nil
	}
	members := make([]any, len(seatIDs))
	for i, id := range seatIDs {
		members[i] = id
	}
	if err := c.rdb.SRem(ctx, soldKey(sessionID), members...).Err(); err != nil {
		return fmt.Errorf("remove sold seats of session %d: %w", sessionID, err)
	}
	return nil
}

func decodeSold(members []string) ([]int32, error) {
	ids := make([]int32, 0, len(members))
	for _, m := range members {
		if m == soldSentinel {
			continue
		}
		id, err := parseID(m)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, nil
}
