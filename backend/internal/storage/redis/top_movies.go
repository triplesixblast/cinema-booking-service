package redis

import (
	"context"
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
