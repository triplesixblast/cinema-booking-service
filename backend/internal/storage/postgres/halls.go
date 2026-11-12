package postgres

import (
	"context"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
)

type Halls struct {
	db *DB
}

func NewHalls(db *DB) *Halls {
	return &Halls{db: db}
}

func (r *Halls) List(ctx context.Context) ([]domain.Hall, error) {
	rows, err := r.db.queries(ctx).ListHalls(ctx)
	if err != nil {
		return nil, fmt.Errorf("list halls: %w", mapError(err))
	}
	halls := make([]domain.Hall, len(rows))
	for i, row := range rows {
		halls[i] = domain.Hall{ID: row.ID, Name: row.Name, Type: domain.HallType(row.HallType), SeatCount: row.SeatCount}
	}
	return halls, nil
}

func (r *Halls) ByID(ctx context.Context, id int32) (domain.Hall, error) {
	row, err := r.db.queries(ctx).GetHall(ctx, id)
	if err != nil {
		return domain.Hall{}, fmt.Errorf("get hall %d: %w", id, mapError(err))
	}
	return domain.Hall{ID: row.ID, Name: row.Name, Type: domain.HallType(row.HallType), SeatCount: row.SeatCount}, nil
}

// Create добавляет зал и все его места одной транзакцией
func (r *Halls) Create(ctx context.Context, in domain.HallInput, rows []domain.SeatRow) (domain.Hall, error) {
	var hall domain.Hall
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		q := r.db.queries(ctx)
		id, err := q.CreateHall(ctx, sqlcgen.CreateHallParams{Name: in.Name, HallType: string(in.Type)})
		if err != nil {
			return fmt.Errorf("create hall: %w", mapError(err))
		}
		counts := make([]int32, len(rows))
		types := make([]string, len(rows))
		for i, row := range rows {
			counts[i] = row.Seats
			types[i] = string(row.Type)
		}
		err = q.CreateHallSeats(ctx, sqlcgen.CreateHallSeatsParams{HallID: id, SeatCounts: counts, SeatTypes: types})
		if err != nil {
			return fmt.Errorf("create hall %d seats: %w", id, mapError(err))
		}
		hall, err = r.ByID(ctx, id)
		return err
	})
	return hall, err
}

// Update меняет название и тип зала, места остаются как были
func (r *Halls) Update(ctx context.Context, id int32, in domain.HallInput) (domain.Hall, error) {
	n, err := r.db.queries(ctx).UpdateHall(ctx, sqlcgen.UpdateHallParams{ID: id, Name: in.Name, HallType: string(in.Type)})
	if err != nil {
		return domain.Hall{}, fmt.Errorf("update hall %d: %w", id, mapError(err))
	}
	if n == 0 {
		return domain.Hall{}, fmt.Errorf("update hall %d: %w", id, domain.ErrNotFound)
	}
	return r.ByID(ctx, id)
}

func (r *Halls) Delete(ctx context.Context, id int32) error {
	n, err := r.db.queries(ctx).DeleteHall(ctx, id)
	if err != nil {
		return fmt.Errorf("delete hall %d: %w", id, mapDeleteError(err))
	}
	if n == 0 {
		return fmt.Errorf("delete hall %d: %w", id, domain.ErrNotFound)
	}
	return nil
}
