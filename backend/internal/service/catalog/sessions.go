package catalog

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	afishaPeriod = 7 * 24 * time.Hour
	loadTimeout  = 5 * time.Second
	dropTimeout  = 2 * time.Second
)

type SessionRepository interface {
	List(ctx context.Context, f domain.SessionFilter) ([]domain.AfishaSession, error)
	ByID(ctx context.Context, id int32) (domain.Session, error)
	Create(ctx context.Context, in domain.SessionInput) (domain.Session, error)
	Update(ctx context.Context, id int32, in domain.SessionInput) (domain.Session, error)
	Delete(ctx context.Context, id int32) error
	IDsByMovie(ctx context.Context, movieID int32) ([]int32, error)
	IDsByHall(ctx context.Context, hallID int32) ([]int32, error)
}

type SessionCache interface {
	Get(ctx context.Context, id int32) (domain.Session, bool, error)
	Set(ctx context.Context, s domain.Session) error
	Delete(ctx context.Context, ids ...int32) error
}

// Sessions — афиша: сеансы выбранного дня по поясу кинотеатра или неделя от текущего момента
func (s *Service) Sessions(ctx context.Context, q domain.SessionQuery) ([]domain.AfishaSession, error) {
	f := domain.SessionFilter{MovieID: q.MovieID}
	if q.Day.IsZero() {
		f.From = s.now()
		f.To = f.From.Add(afishaPeriod)
	} else {
		y, m, d := q.Day.Date()
		f.From = time.Date(y, m, d, 0, 0, 0, 0, s.loc)
		f.To = f.From.AddDate(0, 0, 1)
	}
	return s.sessions.List(ctx, f)
}

// Session отдаёт карточку сеанса из кэша, а при промахе загружает её из базы.
// если Redis недоступен, карточка всё равно читается из базы
func (s *Service) Session(ctx context.Context, id int32) (domain.Session, error) {
	cached, ok, err := s.cache.Get(ctx, id)
	s.metrics.CacheLookup("session_card", ok, err)
	cacheUp := err == nil
	if !cacheUp {
		s.log.WarnContext(ctx, "session cache read failed", slog.Int("session_id", int(id)), slog.Any("error", err))
	} else if ok {
		return cached, nil
	}

	// одновременные промахи по одному сеансу идут в базу одним запросом
	ch := s.flight.DoChan(strconv.Itoa(int(id)), func() (any, error) {
		// результат ждут все, поэтому уход первого клиента загрузку не отменяет
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), loadTimeout)
		defer cancel()
		session, err := s.sessions.ByID(ctx, id)
		if err != nil {
			return nil, err
		}
		if !cacheUp {
			return session, nil // Redis только что не ответил, второй раз не ждём
		}
		if err := s.cache.Set(ctx, session); err != nil {
			s.log.WarnContext(ctx, "session cache write failed", slog.Int("session_id", int(id)), slog.Any("error", err))
		}
		return session, nil
	})

	select {
	case res := <-ch:
		if res.Err != nil {
			return domain.Session{}, res.Err
		}
		session, _ := res.Val.(domain.Session)
		return session, nil
	case <-ctx.Done():
		return domain.Session{}, ctx.Err()
	}
}

func (s *Service) CreateSession(ctx context.Context, in domain.SessionInput) (domain.Session, error) {
	return s.sessions.Create(ctx, in)
}

func (s *Service) UpdateSession(ctx context.Context, id int32, in domain.SessionInput) (domain.Session, error) {
	session, err := s.sessions.Update(ctx, id, in)
	if err != nil {
		return domain.Session{}, err
	}
	s.dropCards(ctx, id)
	return session, nil
}

func (s *Service) DeleteSession(ctx context.Context, id int32) error {
	if err := s.sessions.Delete(ctx, id); err != nil {
		return err
	}
	s.dropCards(ctx, id)
	return nil
}

// dropCards удаляет карточки из кэша после изменения в базе. изменение уже сохранено,
// поэтому ошибку Redis только логируем: устаревшая карточка проживёт не дольше часа
func (s *Service) dropCards(ctx context.Context, ids ...int32) {
	if len(ids) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dropTimeout)
	defer cancel()
	if err := s.cache.Delete(ctx, ids...); err != nil {
		s.log.ErrorContext(ctx, "session cache invalidation failed", slog.Any("session_ids", ids), slog.Any("error", err))
		s.metrics.RedisSyncFailed("session_cache")
	}
}

func (s *Service) dropCardsOf(ctx context.Context, list func(context.Context, int32) ([]int32, error), id int32) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), dropTimeout)
	defer cancel()
	ids, err := list(ctx, id)
	if err != nil {
		s.log.ErrorContext(ctx, "list sessions for cache invalidation failed", slog.Any("error", err))
		return
	}
	s.dropCards(ctx, ids...)
}
