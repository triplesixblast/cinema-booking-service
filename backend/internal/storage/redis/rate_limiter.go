package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// RateLimiter считает попытки в окне фиксированной длины в ключе rate:{name}
type RateLimiter struct {
	rdb *goredis.Client
}

func NewRateLimiter(rdb *goredis.Client) *RateLimiter {
	return &RateLimiter{rdb: rdb}
}

// Allow засчитывает попытку и отвечает, укладывается ли она в limit.
// если нет, возвращает, через сколько окно начнётся заново.
// INCR и EXPIRE NX идут в одной транзакции, иначе счётчик мог бы остаться без срока
func (l *RateLimiter) Allow(ctx context.Context, name string, limit int64, window time.Duration) (bool, time.Duration, error) {
	key := "rate:" + name
	var (
		count *goredis.IntCmd
		ttl   *goredis.DurationCmd
	)
	_, err := l.rdb.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		count = p.Incr(ctx, key)
		p.ExpireNX(ctx, key, window)
		ttl = p.PTTL(ctx, key)
		return nil
	})
	if err != nil {
		return false, 0, fmt.Errorf("rate limit %s: %w", name, err)
	}
	if count.Val() <= limit {
		return true, 0, nil
	}
	if ttl.Val() <= 0 {
		return false, window, nil
	}
	return false, ttl.Val(), nil
}
