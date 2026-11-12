package postgres

import (
	"context"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
)

type Genres struct {
	db *DB
}

func NewGenres(db *DB) *Genres {
	return &Genres{db: db}
}

func (r *Genres) List(ctx context.Context) ([]domain.Genre, error) {
	rows, err := r.db.queries(ctx).ListGenres(ctx)
	if err != nil {
		return nil, fmt.Errorf("list genres: %w", mapError(err))
	}
	genres := make([]domain.Genre, len(rows))
	for i, row := range rows {
		genres[i] = domain.Genre{ID: row.ID, Name: row.Name}
	}
	return genres, nil
}

func (r *Genres) ByID(ctx context.Context, id int32) (domain.Genre, error) {
	row, err := r.db.queries(ctx).GetGenre(ctx, id)
	if err != nil {
		return domain.Genre{}, fmt.Errorf("get genre %d: %w", id, mapError(err))
	}
	return domain.Genre{ID: row.ID, Name: row.Name}, nil
}

func (r *Genres) Create(ctx context.Context, name string) (domain.Genre, error) {
	row, err := r.db.queries(ctx).CreateGenre(ctx, name)
	if err != nil {
		return domain.Genre{}, fmt.Errorf("create genre: %w", mapError(err))
	}
	return domain.Genre{ID: row.ID, Name: row.Name}, nil
}

func (r *Genres) Update(ctx context.Context, id int32, name string) (domain.Genre, error) {
	row, err := r.db.queries(ctx).UpdateGenre(ctx, sqlcgen.UpdateGenreParams{ID: id, Name: name})
	if err != nil {
		return domain.Genre{}, fmt.Errorf("update genre %d: %w", id, mapError(err))
	}
	return domain.Genre{ID: row.ID, Name: row.Name}, nil
}

func (r *Genres) Delete(ctx context.Context, id int32) error {
	n, err := r.db.queries(ctx).DeleteGenre(ctx, id)
	if err != nil {
		return fmt.Errorf("delete genre %d: %w", id, mapDeleteError(err))
	}
	if n == 0 {
		return fmt.Errorf("delete genre %d: %w", id, domain.ErrNotFound)
	}
	return nil
}
