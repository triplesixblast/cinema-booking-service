package redis

import (
	"context"
	"fmt"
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
	key := soldKey(sessionID)
	members := make([]any, 0, len(seatIDs)+1)
	members = append(members, soldSentinel)
	for _, id := range seatIDs {
		members = append(members, id)
	}
	_, err := c.rdb.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		p.Del(ctx, key)
		p.SAdd(ctx, key, members...)
		p.Expire(ctx, key, soldTTL)
		return nil
	})
	if err != nil {
		return fmt.Errorf("set sold seats of session %d: %w", sessionID, err)
	}
	return nil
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
