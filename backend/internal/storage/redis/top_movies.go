package redis

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	topMoviesTTL = 8 * 24 * time.Hour
	topWeekDays  = 7
)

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

// Week — самые продаваемые фильмы за семь дней по day включительно. сутки считаются
// в поясе day, как и при записи. ZUNION только читает, отсутствующий день — пустое множество
func (t *TopMovies) Week(ctx context.Context, day time.Time, limit int) ([]domain.MovieTickets, error) {
	keys := make([]string, topWeekDays)
	for i := range keys {
		keys[i] = topMoviesKey(day.AddDate(0, 0, -i))
	}
	zs, err := t.rdb.ZUnionWithScores(ctx, goredis.ZStore{Keys: keys}).Result()
	if err != nil {
		return nil, fmt.Errorf("union %s..%s: %w", keys[len(keys)-1], keys[0], err)
	}
	return rankMovies(zs, limit)
}

// rankMovies сортирует по убыванию билетов, при равенстве — по id фильма.
// если все билеты на фильм вернули, он остаётся в множестве с нулём, в топ его не берём
func rankMovies(zs []goredis.Z, limit int) ([]domain.MovieTickets, error) {
	out := make([]domain.MovieTickets, 0, len(zs))
	for _, z := range zs {
		if z.Score <= 0 {
			continue
		}
		member, _ := z.Member.(string)
		id, err := strconv.ParseInt(member, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("parse movie id %q: %w", member, err)
		}
		out = append(out, domain.MovieTickets{MovieID: int32(id), Tickets: int64(z.Score)})
	}
	slices.SortFunc(out, func(a, b domain.MovieTickets) int {
		return cmp.Or(cmp.Compare(b.Tickets, a.Tickets), cmp.Compare(a.MovieID, b.MovieID))
	})
	return out[:min(max(limit, 0), len(out))], nil
}
