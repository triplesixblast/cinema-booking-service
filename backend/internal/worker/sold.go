package worker

import (
	"context"
	"fmt"
	"log/slog"
)

type UpcomingSessions interface {
	UpcomingIDs(ctx context.Context) ([]int32, error)
}

type SoldSeats interface {
	SoldSeatIDs(ctx context.Context, sessionID int32) ([]int32, error)
}

type SoldCache interface {
	Reconcile(ctx context.Context, sessionID int32, load func(context.Context) ([]int32, error)) (bool, error)
}

// SoldSync сверяет проданные места в кэше с базой. они расходятся, если после покупки или
// возврата Redis не ответил, и тогда схема зала врёт, пока кэш не истечёт
type SoldSync struct {
	sessions UpcomingSessions
	seats    SoldSeats
	cache    SoldCache
	log      *slog.Logger
}

func NewSoldSync(sessions UpcomingSessions, seats SoldSeats, cache SoldCache, log *slog.Logger) *SoldSync {
	return &SoldSync{sessions: sessions, seats: seats, cache: cache, log: log}
}

// Run сверяет только будущие сеансы: на начавшиеся билет уже не купить и не вернуть
func (s *SoldSync) Run(ctx context.Context) error {
	ids, err := s.sessions.UpcomingIDs(ctx)
	if err != nil {
		return err
	}
	var (
		failed   int
		firstErr error
	)
	for _, id := range ids {
		fixed, err := s.cache.Reconcile(ctx, id, func(ctx context.Context) ([]int32, error) {
			return s.seats.SoldSeatIDs(ctx, id)
		})
		if err != nil {
			failed++
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if fixed {
			s.log.InfoContext(ctx, "stale sold seats cache fixed", slog.Int("session_id", int(id)))
		}
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d sessions not reconciled: %w", failed, len(ids), firstErr)
	}
	return nil
}
