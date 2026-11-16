package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

const topMoviesTTL = 8 * 24 * time.Hour

func topMoviesKey(day time.Time) string {
	return "top:movies:" + day.Format(time.DateOnly)
}

type TopMovies struct {
	rdb *goredis.Client
}

func NewTopMovies(rdb *goredis.Client) *TopMovies {
	return &TopMovies{rdb: rdb}
}

func (t *TopMovies) Add(ctx context.Context, day time.Time, movieID int32, tickets int) error {
	key := topMoviesKey(day)
	_, err := t.rdb.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		p.ZIncrBy(ctx, key, float64(tickets), strconv.Itoa(int(movieID)))
		p.Expire(ctx, key, topMoviesTTL)
		return nil
	})
	if err != nil {
		return fmt.Errorf("add %d tickets of movie %d to %s: %w", tickets, movieID, key, err)
	}
	return nil
}

// Remove вычитает возвращённые билеты. ZADD XX не заводит фильм заново, если день
// уже истёк или фильма в нём нет, поэтому в топе не появится отрицательный счёт
func (t *TopMovies) Remove(ctx context.Context, day time.Time, movieID int32, tickets int) error {
	key := topMoviesKey(day)
	err := t.rdb.ZAddArgsIncr(ctx, key, goredis.ZAddArgs{
		XX:      true,
		Members: []goredis.Z{{Score: -float64(tickets), Member: strconv.Itoa(int(movieID))}},
	}).Err()
	if err != nil && !errors.Is(err, goredis.Nil) {
		return fmt.Errorf("remove %d tickets of movie %d from %s: %w", tickets, movieID, key, err)
	}
	return nil
}
