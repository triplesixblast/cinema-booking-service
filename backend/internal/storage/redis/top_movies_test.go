package redis

import (
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func TestTopMoviesKey(t *testing.T) {
	msk := time.FixedZone("MSK", 3*3600)
	night := time.Date(2026, 11, 12, 22, 30, 0, 0, time.UTC)

	assert.Equal(t, "top:movies:2026-11-13", topMoviesKey(night.In(msk)), "день берётся в поясе переданного времени")
	assert.Equal(t, "top:movies:2026-11-12", topMoviesKey(night))
}

func TestRankMovies(t *testing.T) {
	// ZUNION отдаёт по возрастанию счёта
	zs := []goredis.Z{
		{Member: "7", Score: 0},
		{Member: "5", Score: 2},
		{Member: "9", Score: 4},
		{Member: "3", Score: 4},
		{Member: "1", Score: 10},
	}

	top, err := rankMovies(zs, 3)
	require.NoError(t, err)
	assert.Equal(t, []domain.MovieTickets{{MovieID: 1, Tickets: 10}, {MovieID: 3, Tickets: 4}, {MovieID: 9, Tickets: 4}}, top)

	top, err = rankMovies(zs, 10)
	require.NoError(t, err)
	assert.Len(t, top, 4, "фильм, на который вернули все билеты, в топ не попадает")

	_, err = rankMovies([]goredis.Z{{Member: "abc", Score: 1}}, 10)
	assert.Error(t, err)
}
