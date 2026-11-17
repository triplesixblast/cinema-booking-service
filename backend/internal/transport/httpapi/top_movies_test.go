package httpapi

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func (f *fakeCatalog) TopMovies(_ context.Context, limit int) ([]domain.TopMovie, error) {
	f.called, f.limit = true, limit
	return []domain.TopMovie{{Movie: testMovie, Tickets: 12}}, f.err
}

func TestTopMovies(t *testing.T) {
	fake := &fakeCatalog{}
	rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/top-movies", "", "")

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, 10, fake.limit)
	assert.JSONEq(t, `{"items": [{
		"movie": {"id": 42, "title": "Дюна", "duration_min": 155, "age_rating": "12+", "release_year": 2021,
		          "genres": [{"id": 3, "name": "Фантастика"}]},
		"tickets": 12
	}]}`, rec.Body.String())

	fake = &fakeCatalog{}
	rec = send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/top-movies?limit=3", "", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, 3, fake.limit)
}

func TestTopMoviesLimit(t *testing.T) {
	for query, msg := range map[string]string{
		"?limit=0":  "Не меньше 1",
		"?limit=21": "Не больше 20",
	} {
		t.Run(query, func(t *testing.T) {
			fake := &fakeCatalog{}
			rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/top-movies"+query, "", "")
			assertFields(t, rec, map[string]string{"limit": msg})
			assert.False(t, fake.called)
		})
	}

	rec := send(t, newCatalogServer(t, &fakeCatalog{}), http.MethodGet, "/api/v1/top-movies?limit=abc", "", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestTopMoviesError(t *testing.T) {
	rec := send(t, newCatalogServer(t, &fakeCatalog{err: errors.New("redis down")}), http.MethodGet, "/api/v1/top-movies", "", "")

	assert.Equal(t, http.StatusInternalServerError, rec.Code)
	assert.NotContains(t, rec.Body.String(), "redis down")
}
