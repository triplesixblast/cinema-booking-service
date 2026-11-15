package postgres

import (
	"context"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type Seats struct {
	db *DB
}

func NewSeats(db *DB) *Seats {
	return &Seats{db: db}
}

func (r *Seats) SessionSeats(ctx context.Context, sessionID int32) ([]domain.Seat, error) {
	rows, err := r.db.queries(ctx).ListSessionSeats(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list seats of session %d: %w", sessionID, mapError(err))
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("list seats of session %d: %w", sessionID, domain.ErrNotFound)
	}
	seats := make([]domain.Seat, len(rows))
	for i, row := range rows {
		seats[i] = domain.Seat{
			ID:     row.ID,
			Row:    row.RowNum,
			Number: row.SeatNum,
			Type:   domain.SeatType(row.SeatType),
			Price:  row.Price,
		}
	}
	return seats, nil
}

func (r *Seats) SoldSeatIDs(ctx context.Context, sessionID int32) ([]int32, error) {
	ids, err := r.db.queries(ctx).ListSoldSeatIDs(ctx, sessionID)
	if err != nil {
		return nil, fmt.Errorf("list sold seats of session %d: %w", sessionID, mapError(err))
	}
	return ids, nil
}
