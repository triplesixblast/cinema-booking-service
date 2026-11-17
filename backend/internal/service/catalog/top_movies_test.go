package catalog

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type fakeTop struct {
	ranked []domain.MovieTickets
	err    error
	day    time.Time
	limit  int
}

func (f *fakeTop) Week(_ context.Context, day time.Time, limit int) ([]domain.MovieTickets, error) {
	f.day, f.limit = day, limit
	return f.ranked, f.err
}

type moviesByID struct {
	MovieRepository
	movies []domain.Movie
	ids    []int32
}

func (f *moviesByID) ByIDs(_ context.Context, ids []int32) ([]domain.Movie, error) {
	f.ids = ids
	return f.movies, nil
}

func newTopService(top *fakeTop, movies *moviesByID) *Service {
	return NewService(Deps{Movies: movies, Top: top, Location: msk, Now: testNow.UTC})
}

func TestTopMovies(t *testing.T) {
	top := &fakeTop{ranked: []domain.MovieTickets{{MovieID: 3, Tickets: 9}, {MovieID: 7, Tickets: 5}, {MovieID: 1, Tickets: 2}}}
	// база отдаёт фильмы в своём порядке, фильма 7 в ней нет
	movies := &moviesByID{movies: []domain.Movie{{ID: 1, Title: "Тихий дом"}, {ID: 3, Title: "Кот в большом городе"}}}

	got, err := newTopService(top, movies).TopMovies(t.Context(), 5)

	require.NoError(t, err)
	assert.Equal(t, []domain.TopMovie{
		{Movie: domain.Movie{ID: 3, Title: "Кот в большом городе"}, Tickets: 9},
		{Movie: domain.Movie{ID: 1, Title: "Тихий дом"}, Tickets: 2},
	}, got)
	assert.Equal(t, []int32{3, 7, 1}, movies.ids)
	assert.Equal(t, 5, top.limit)
	assert.Equal(t, testNow, top.day, "неделя считается в поясе кинотеатра")
}

func TestTopMoviesEmpty(t *testing.T) {
	movies := &moviesByID{}

	got, err := newTopService(&fakeTop{}, movies).TopMovies(t.Context(), 5)

	require.NoError(t, err)
	assert.Equal(t, []domain.TopMovie{}, got)
	assert.Nil(t, movies.ids, "без рейтинга в базу не ходим")
}

func TestTopMoviesError(t *testing.T) {
	errRedis := errors.New("redis down")

	_, err := newTopService(&fakeTop{err: errRedis}, &moviesByID{}).TopMovies(t.Context(), 5)

	assert.ErrorIs(t, err, errRedis)
}
