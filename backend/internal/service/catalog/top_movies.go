package catalog

import (
	"context"
	"time"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type TopMovies interface {
	Week(ctx context.Context, day time.Time, limit int) ([]domain.MovieTickets, error)
}

// TopMovies — фильмы, на которые за последние семь дней продали больше всего билетов
func (s *Service) TopMovies(ctx context.Context, limit int) ([]domain.TopMovie, error) {
	ranked, err := s.top.Week(ctx, s.now().In(s.loc), limit)
	if err != nil {
		return nil, err
	}
	if len(ranked) == 0 {
		return []domain.TopMovie{}, nil
	}
	ids := make([]int32, len(ranked))
	for i, r := range ranked {
		ids[i] = r.MovieID
	}
	movies, err := s.movies.ByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	byID := make(map[int32]domain.Movie, len(movies))
	for _, m := range movies {
		byID[m.ID] = m
	}
	top := make([]domain.TopMovie, 0, len(ranked))
	for _, r := range ranked {
		// в рейтинге может остаться фильм, которого уже нет в базе
		if m, ok := byID[r.MovieID]; ok {
			top = append(top, domain.TopMovie{Movie: m, Tickets: r.Tickets})
		}
	}
	return top, nil
}
