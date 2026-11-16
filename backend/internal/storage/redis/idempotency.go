package redis

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func idempotencyKey(customerID int32, key string) string {
	return fmt.Sprintf("idem:%d:%s", customerID, key)
}

type idempotencyValue struct {
	Fingerprint string          `json:"fingerprint"`
	Response    json.RawMessage `json:"response,omitempty"`
}

type Idempotency struct {
	rdb *goredis.Client
}

func NewIdempotency(rdb *goredis.Client) *Idempotency {
	return &Idempotency{rdb: rdb}
}

// Claim занимает ключ на ttl. если ключ уже занят, возвращает false и то, что под ним лежит
func (s *Idempotency) Claim(ctx context.Context, customerID int32, key, fingerprint string, ttl time.Duration) (domain.IdempotencyRecord, bool, error) {
	value, err := json.Marshal(idempotencyValue{Fingerprint: fingerprint})
	if err != nil {
		return domain.IdempotencyRecord{}, false, fmt.Errorf("encode idempotency record: %w", err)
	}
	prev, err := s.rdb.SetArgs(ctx, idempotencyKey(customerID, key), value,
		goredis.SetArgs{Mode: "NX", Get: true, TTL: ttl}).Result()
	if errors.Is(err, goredis.Nil) {
		return domain.IdempotencyRecord{}, true, nil
	}
	if err != nil {
		return domain.IdempotencyRecord{}, false, fmt.Errorf("claim idempotency key of customer %d: %w", customerID, err)
	}
	rec, err := decodeIdempotency(prev)
	if err != nil {
		return domain.IdempotencyRecord{}, false, fmt.Errorf("idempotency key of customer %d: %w", customerID, err)
	}
	return rec, false, nil
}

func (s *Idempotency) Save(ctx context.Context, customerID int32, key string, rec domain.IdempotencyRecord, ttl time.Duration) error {
	value, err := json.Marshal(idempotencyValue{Fingerprint: rec.Fingerprint, Response: rec.Response})
	if err != nil {
		return fmt.Errorf("encode idempotency record: %w", err)
	}
	if err := s.rdb.Set(ctx, idempotencyKey(customerID, key), value, ttl).Err(); err != nil {
		return fmt.Errorf("save idempotency key of customer %d: %w", customerID, err)
	}
	return nil
}

func (s *Idempotency) Forget(ctx context.Context, customerID int32, key string) error {
	if err := s.rdb.Del(ctx, idempotencyKey(customerID, key)).Err(); err != nil {
		return fmt.Errorf("forget idempotency key of customer %d: %w", customerID, err)
	}
	return nil
}

func decodeIdempotency(raw string) (domain.IdempotencyRecord, error) {
	var v idempotencyValue
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return domain.IdempotencyRecord{}, fmt.Errorf("decode record: %w", err)
	}
	return domain.IdempotencyRecord{Fingerprint: v.Fingerprint, Response: v.Response}, nil
}
