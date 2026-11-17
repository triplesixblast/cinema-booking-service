package postgres

import (
	"context"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
)

type Sessions struct {
	db *DB
}

func NewSessions(db *DB) *Sessions {
	return &Sessions{db: db}
}

func (r *Sessions) List(ctx context.Context, f domain.SessionFilter) ([]domain.Session, error) {
	var movieID *int32
	if f.MovieID != 0 {
		movieID = &f.MovieID
	}
	rows, err := r.db.queries(ctx).ListSessions(ctx, sqlcgen.ListSessionsParams{
		StartsFrom: f.From,
		StartsTo:   f.To,
		MovieID:    movieID,
	})
	if err != nil {
		return nil, fmt.Errorf("list sessions: %w", mapError(err))
	}
	sessions := make([]domain.Session, len(rows))
	for i := range rows {
		row := &rows[i]
		sessions[i] = domain.Session{
			ID:        row.ID,
			StartsAt:  row.StartsAt,
			BasePrice: row.BasePrice,
			Movie:     domain.SessionMovie{ID: row.MovieID, Title: row.Title, DurationMin: row.DurationMin, AgeRating: row.AgeRating},
			Hall:      domain.SessionHall{ID: row.HallID, Name: row.HallName, Type: domain.HallType(row.HallType)},
			FreeSeats: row.FreeSeats,
		}
	}
	return sessions, nil
}

func (r *Sessions) ByID(ctx context.Context, id int32) (domain.Session, error) {
	row, err := r.db.queries(ctx).GetSession(ctx, id)
	if err != nil {
		return domain.Session{}, fmt.Errorf("get session %d: %w", id, mapError(err))
	}
	return domain.Session{
		ID:        row.ID,
		StartsAt:  row.StartsAt,
		BasePrice: row.BasePrice,
		Movie:     domain.SessionMovie{ID: row.MovieID, Title: row.Title, DurationMin: row.DurationMin, AgeRating: row.AgeRating},
		Hall:      domain.SessionHall{ID: row.HallID, Name: row.HallName, Type: domain.HallType(row.HallType)},
	}, nil
}

func (r *Sessions) Create(ctx context.Context, in domain.SessionInput) (domain.Session, error) {
	var session domain.Session
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		id, err := r.db.queries(ctx).CreateSession(ctx, sqlcgen.CreateSessionParams{
			MovieID:   in.MovieID,
			HallID:    in.HallID,
			StartsAt:  in.StartsAt,
			BasePrice: in.BasePrice,
		})
		if err != nil {
			return fmt.Errorf("create session: %w", mapError(err))
		}
		session, err = r.ByID(ctx, id)
		return err
	})
	return session, err
}

func (r *Sessions) Update(ctx context.Context, id int32, in domain.SessionInput) (domain.Session, error) {
	var session domain.Session
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		n, err := r.db.queries(ctx).UpdateSession(ctx, sqlcgen.UpdateSessionParams{
			ID:        id,
			MovieID:   in.MovieID,
			HallID:    in.HallID,
			StartsAt:  in.StartsAt,
			BasePrice: in.BasePrice,
		})
		if err != nil {
			return fmt.Errorf("update session %d: %w", id, mapError(err))
		}
		if n == 0 {
			return fmt.Errorf("update session %d: %w", id, domain.ErrNotFound)
		}
		session, err = r.ByID(ctx, id)
		return err
	})
	return session, err
}

func (r *Sessions) Delete(ctx context.Context, id int32) error {
	n, err := r.db.queries(ctx).DeleteSession(ctx, id)
	if err != nil {
		return fmt.Errorf("delete session %d: %w", id, mapDeleteError(err))
	}
	if n == 0 {
		return fmt.Errorf("delete session %d: %w", id, domain.ErrNotFound)
	}
	return nil
}

func (r *Sessions) IDsByMovie(ctx context.Context, movieID int32) ([]int32, error) {
	ids, err := r.db.queries(ctx).ListSessionIDsByMovie(ctx, movieID)
	if err != nil {
		return nil, fmt.Errorf("list sessions of movie %d: %w", movieID, mapError(err))
	}
	return ids, nil
}

func (r *Sessions) IDsByHall(ctx context.Context, hallID int32) ([]int32, error) {
	ids, err := r.db.queries(ctx).ListSessionIDsByHall(ctx, hallID)
	if err != nil {
		return nil, fmt.Errorf("list sessions of hall %d: %w", hallID, mapError(err))
	}
	return ids, nil
}

func (r *Sessions) UpcomingIDs(ctx context.Context) ([]int32, error) {
	ids, err := r.db.queries(ctx).ListUpcomingSessionIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("list upcoming sessions: %w", mapError(err))
	}
	return ids, nil
}
