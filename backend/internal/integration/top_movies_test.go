//go:build integration

package integration

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/catalog"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/redis"
)

func TestTopMoviesWeek(t *testing.T) {
	ctx := t.Context()
	top := redis.NewTopMovies(rdb)
	movies := postgres.NewMovies(db)
	// неделя в прошлом: покупки других тестов пишут в сегодняшний ключ
	today := time.Date(2001, 3, 10, 12, 0, 0, 0, loc)
	newMovie := func() int32 {
		t.Helper()
		m, err := movies.Create(ctx, domain.MovieInput{Title: fmt.Sprintf("Топ %d", seq.Add(1)), DurationMin: 90, AgeRating: "6+"})
		require.NoError(t, err)
		return m.ID
	}
	first, second, refunded, old := newMovie(), newMovie(), newMovie(), newMovie()
	const missing = 1 << 30

	for _, add := range []struct {
		daysAgo int
		movie   int32
		tickets int
	}{
		{0, first, 2},
		{1, first, 4},
		{6, second, 5}, // первый день недели
		{7, old, 100},  // уже не входит в неделю
		{0, refunded, 3},
		{0, missing, 50},
	} {
		require.NoError(t, top.Add(ctx, today.AddDate(0, 0, -add.daysAgo), add.movie, add.tickets))
	}
	require.NoError(t, top.Remove(ctx, today, refunded, 3))

	svc := catalog.NewService(catalog.Deps{Movies: movies, Top: top, Location: loc, Now: func() time.Time { return today }})
	got, err := svc.TopMovies(ctx, 10)
	require.NoError(t, err)

	require.Len(t, got, 2, "нет фильма с вернутыми билетами, фильма старше недели и фильма, которого нет в базе")
	assert.Equal(t, first, got[0].Movie.ID)
	assert.Equal(t, int64(6), got[0].Tickets, "дни недели складываются")
	assert.NotEmpty(t, got[0].Movie.Title)
	assert.Equal(t, second, got[1].Movie.ID)
	assert.Equal(t, int64(5), got[1].Tickets)
}
