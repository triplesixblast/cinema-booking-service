package postgres

import (
	"context"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
)

type Movies struct {
	db *DB
}

func NewMovies(db *DB) *Movies {
	return &Movies{db: db}
}

func (r *Movies) List(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Movie], error) {
	pattern := likePattern(q.Search)
	rows, err := r.db.queries(ctx).ListMovies(ctx, sqlcgen.ListMoviesParams{
		Pattern:   pattern,
		RowLimit:  q.Limit,
		RowOffset: q.Offset,
	})
	if err != nil {
		return domain.Page[domain.Movie]{}, fmt.Errorf("list movies: %w", mapError(err))
	}

	movies := make([]domain.Movie, len(rows))
	var firstTotal int64
	for i, row := range rows {
		movies[i] = toMovie(sqlcgen.Movie{
			ID:          row.ID,
			Title:       row.Title,
			DurationMin: row.DurationMin,
			AgeRating:   row.AgeRating,
			ReleaseYear: row.ReleaseYear,
			Description: row.Description,
		})
	}
	if len(rows) > 0 {
		firstTotal = rows[0].Total
	}
	total, err := pageTotal(ctx, firstTotal, len(rows), q.Offset, func(ctx context.Context) (int64, error) {
		return r.db.queries(ctx).CountMovies(ctx, pattern)
	})
	if err != nil {
		return domain.Page[domain.Movie]{}, fmt.Errorf("count movies: %w", mapError(err))
	}
	if err := r.attachGenres(ctx, movies); err != nil {
		return domain.Page[domain.Movie]{}, err
	}
	return domain.Page[domain.Movie]{Items: movies, Total: total}, nil
}

func (r *Movies) ByID(ctx context.Context, id int32) (domain.Movie, error) {
	row, err := r.db.queries(ctx).GetMovie(ctx, id)
	if err != nil {
		return domain.Movie{}, fmt.Errorf("get movie %d: %w", id, mapError(err))
	}
	movies := []domain.Movie{toMovie(row)}
	if err := r.attachGenres(ctx, movies); err != nil {
		return domain.Movie{}, err
	}
	return movies[0], nil
}

// ByIDs возвращает найденные фильмы в произвольном порядке, ненайденные пропускает
func (r *Movies) ByIDs(ctx context.Context, ids []int32) ([]domain.Movie, error) {
	rows, err := r.db.queries(ctx).ListMoviesByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list movies %v: %w", ids, mapError(err))
	}
	movies := make([]domain.Movie, len(rows))
	for i, row := range rows {
		movies[i] = toMovie(row)
	}
	if err := r.attachGenres(ctx, movies); err != nil {
		return nil, err
	}
	return movies, nil
}

// Create добавляет фильм вместе с жанрами одной транзакцией
func (r *Movies) Create(ctx context.Context, in domain.MovieInput) (domain.Movie, error) {
	var movie domain.Movie
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		id, err := r.db.queries(ctx).CreateMovie(ctx, sqlcgen.CreateMovieParams{
			Title:       in.Title,
			DurationMin: in.DurationMin,
			AgeRating:   in.AgeRating,
			ReleaseYear: nullIfZero(in.ReleaseYear),
			Description: nullIfEmpty(in.Description),
		})
		if err != nil {
			return fmt.Errorf("create movie: %w", mapError(err))
		}
		if err := r.addGenres(ctx, id, in.GenreIDs); err != nil {
			return err
		}
		movie, err = r.ByID(ctx, id)
		return err
	})
	return movie, err
}

// Update меняет фильм и полностью заменяет список его жанров
func (r *Movies) Update(ctx context.Context, id int32, in domain.MovieInput) (domain.Movie, error) {
	var movie domain.Movie
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		q := r.db.queries(ctx)
		n, err := q.UpdateMovie(ctx, sqlcgen.UpdateMovieParams{
			ID:          id,
			Title:       in.Title,
			DurationMin: in.DurationMin,
			AgeRating:   in.AgeRating,
			ReleaseYear: nullIfZero(in.ReleaseYear),
			Description: nullIfEmpty(in.Description),
		})
		if err != nil {
			return fmt.Errorf("update movie %d: %w", id, mapError(err))
		}
		if n == 0 {
			return fmt.Errorf("update movie %d: %w", id, domain.ErrNotFound)
		}
		if err := q.DeleteMovieGenres(ctx, id); err != nil {
			return fmt.Errorf("clear movie %d genres: %w", id, mapError(err))
		}
		if err := r.addGenres(ctx, id, in.GenreIDs); err != nil {
			return err
		}
		movie, err = r.ByID(ctx, id)
		return err
	})
	return movie, err
}

func (r *Movies) Delete(ctx context.Context, id int32) error {
	n, err := r.db.queries(ctx).DeleteMovie(ctx, id)
	if err != nil {
		return fmt.Errorf("delete movie %d: %w", id, mapDeleteError(err))
	}
	if n == 0 {
		return fmt.Errorf("delete movie %d: %w", id, domain.ErrNotFound)
	}
	return nil
}

func (r *Movies) addGenres(ctx context.Context, movieID int32, genreIDs []int32) error {
	if len(genreIDs) == 0 {
		return nil
	}
	err := r.db.queries(ctx).AddMovieGenres(ctx, sqlcgen.AddMovieGenresParams{MovieID: movieID, GenreIds: genreIDs})
	if err != nil {
		return fmt.Errorf("add movie %d genres: %w", movieID, mapError(err))
	}
	return nil
}

// attachGenres подгружает жанры сразу для всех фильмов одним запросом
func (r *Movies) attachGenres(ctx context.Context, movies []domain.Movie) error {
	if len(movies) == 0 {
		return nil
	}
	ids := make([]int32, len(movies))
	index := make(map[int32]int, len(movies))
	for i, m := range movies {
		ids[i] = m.ID
		index[m.ID] = i
	}
	rows, err := r.db.queries(ctx).ListMovieGenres(ctx, ids)
	if err != nil {
		return fmt.Errorf("list movie genres: %w", mapError(err))
	}
	for _, row := range rows {
		m := &movies[index[row.MovieID]]
		m.Genres = append(m.Genres, domain.Genre{ID: row.ID, Name: row.Name})
	}
	return nil
}

func toMovie(row sqlcgen.Movie) domain.Movie {
	m := domain.Movie{
		ID:          row.ID,
		Title:       row.Title,
		DurationMin: row.DurationMin,
		AgeRating:   row.AgeRating,
		Genres:      []domain.Genre{},
	}
	if row.ReleaseYear != nil {
		m.ReleaseYear = *row.ReleaseYear
	}
	if row.Description != nil {
		m.Description = *row.Description
	}
	return m
}

func nullIfZero(v int32) *int32 {
	if v == 0 {
		return nil
	}
	return &v
}
