package redis

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const sessionInfoTTL = time.Hour

func sessionInfoKey(id int32) string {
	return fmt.Sprintf("session:%d:info", id)
}

// SessionCache хранит карточку сеанса в хеше session:{id}:info
type SessionCache struct {
	rdb *goredis.Client
	loc *time.Location
}

func NewSessionCache(rdb *goredis.Client, loc *time.Location) *SessionCache {
	return &SessionCache{rdb: rdb, loc: loc}
}

// Get возвращает false, если карточки в кэше нет
func (c *SessionCache) Get(ctx context.Context, id int32) (domain.Session, bool, error) {
	fields, err := c.rdb.HGetAll(ctx, sessionInfoKey(id)).Result()
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("get session %d info: %w", id, err)
	}
	if len(fields) == 0 {
		return domain.Session{}, false, nil
	}
	s, err := decodeSession(id, fields, c.loc)
	if err != nil {
		return domain.Session{}, false, fmt.Errorf("decode session %d info: %w", id, err)
	}
	return s, true, nil
}

// Set пишет хеш и срок жизни в MULTI, чтобы ключ не остался без TTL
func (c *SessionCache) Set(ctx context.Context, s domain.Session) error {
	key := sessionInfoKey(s.ID)
	_, err := c.rdb.TxPipelined(ctx, func(p goredis.Pipeliner) error {
		p.HSet(ctx, key, encodeSession(s))
		p.Expire(ctx, key, sessionInfoTTL)
		return nil
	})
	if err != nil {
		return fmt.Errorf("set session %d info: %w", s.ID, err)
	}
	return nil
}

func (c *SessionCache) Delete(ctx context.Context, ids ...int32) error {
	if len(ids) == 0 {
		return nil
	}
	keys := make([]string, len(ids))
	for i, id := range ids {
		keys[i] = sessionInfoKey(id)
	}
	if err := c.rdb.Del(ctx, keys...).Err(); err != nil {
		return fmt.Errorf("delete session info: %w", err)
	}
	return nil
}

func encodeSession(s domain.Session) map[string]string {
	return map[string]string{
		"movie_id":     strconv.Itoa(int(s.Movie.ID)),
		"title":        s.Movie.Title,
		"duration_min": strconv.Itoa(int(s.Movie.DurationMin)),
		"age_rating":   s.Movie.AgeRating,
		"hall_id":      strconv.Itoa(int(s.Hall.ID)),
		"hall":         s.Hall.Name,
		"hall_type":    string(s.Hall.Type),
		"starts_at":    s.StartsAt.Format(time.RFC3339),
		"base_price":   s.BasePrice.String(),
	}
}

func decodeSession(id int32, f map[string]string, loc *time.Location) (domain.Session, error) {
	var errs []error
	number := func(name string) int32 {
		n, err := strconv.ParseInt(f[name], 10, 32)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", name, err))
		}
		return int32(n)
	}
	text := func(name string) string {
		v, ok := f[name]
		if !ok {
			errs = append(errs, fmt.Errorf("%s: missing", name))
		}
		return v
	}

	startsAt, err := time.Parse(time.RFC3339, f["starts_at"])
	if err != nil {
		errs = append(errs, fmt.Errorf("starts_at: %w", err))
	}
	price, err := decimal.NewFromString(f["base_price"])
	if err != nil {
		errs = append(errs, fmt.Errorf("base_price: %w", err))
	}
	s := domain.Session{
		ID:        id,
		StartsAt:  startsAt.In(loc),
		BasePrice: price,
		Movie: domain.SessionMovie{
			ID:          number("movie_id"),
			Title:       text("title"),
			DurationMin: number("duration_min"),
			AgeRating:   text("age_rating"),
		},
		Hall: domain.SessionHall{
			ID:   number("hall_id"),
			Name: text("hall"),
			Type: domain.HallType(text("hall_type")),
		},
	}
	return s, errors.Join(errs...)
}
