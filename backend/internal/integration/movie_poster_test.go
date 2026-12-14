//go:build integration

package integration

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
)

func TestMoviePosterPersistence(t *testing.T) {
	ctx := t.Context()
	movies := postgres.NewMovies(db)
	input := domain.MovieInput{Title: "Poster test", DurationMin: 90, AgeRating: "12+", PosterURL: "https://example.com/poster.jpg"}
	movie, err := movies.Create(ctx, input)
	require.NoError(t, err)
	require.Equal(t, input.PosterURL, movie.PosterURL)
	t.Cleanup(func() { _ = movies.Delete(context.Background(), movie.ID) })

	found, err := movies.ByID(ctx, movie.ID)
	require.NoError(t, err)
	require.Equal(t, input.PosterURL, found.PosterURL)
	foundMany, err := movies.ByIDs(ctx, []int32{movie.ID})
	require.NoError(t, err)
	require.Len(t, foundMany, 1)
	require.Equal(t, input.PosterURL, foundMany[0].PosterURL)
	page, err := movies.List(ctx, domain.ListQuery{Search: input.Title, Limit: 10})
	require.NoError(t, err)
	require.NotEmpty(t, page.Items)
	require.Equal(t, input.PosterURL, page.Items[0].PosterURL)

	input.PosterURL = ""
	updated, err := movies.Update(ctx, movie.ID, input)
	require.NoError(t, err)
	require.Empty(t, updated.PosterURL)
}
