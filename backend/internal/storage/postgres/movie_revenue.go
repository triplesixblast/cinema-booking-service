package postgres

import (
	"context"
	"fmt"
)

type MovieRevenue struct {
	db *DB
}

func NewMovieRevenue(db *DB) *MovieRevenue {
	return &MovieRevenue{db: db}
}

// Refresh пересчитывает movie_revenue, не мешая читать отчёт. false — обновление уже идёт
// в другом инстансе: второй REFRESH ждал бы его блокировку и повторил ту же работу
func (r *MovieRevenue) Refresh(ctx context.Context) (bool, error) {
	refreshed := false
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		q := r.db.queries(ctx)
		locked, err := q.TryLockMovieRevenueRefresh(ctx)
		if err != nil || !locked {
			return err
		}
		if err := q.RefreshMovieRevenue(ctx); err != nil {
			return err
		}
		refreshed = true
		return nil
	})
	if err != nil {
		return false, fmt.Errorf("refresh movie_revenue: %w", mapError(err))
	}
	return refreshed, nil
}
