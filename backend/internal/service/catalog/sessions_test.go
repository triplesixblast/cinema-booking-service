package catalog

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

var (
	msk     = time.FixedZone("MSK", 3*3600)
	testNow = time.Date(2026, 11, 12, 15, 30, 0, 0, msk)

	testSession = domain.Session{
		ID:        4,
		StartsAt:  time.Date(2026, 11, 13, 10, 0, 0, 0, msk),
		BasePrice: decimal.RequireFromString("350"),
		Movie:     domain.SessionMovie{ID: 2, Title: "Кот в большом городе", DurationMin: 95, AgeRating: "0+"},
		Hall:      domain.SessionHall{ID: 1, Name: "Зал 1", Type: domain.Hall2D},
	}
	errRedisDown = errors.New("redis: connection refused")
)

type fakeSessions struct {
	SessionRepository
	loads   atomic.Int32
	gate    chan struct{} // если задан, ByID ждёт, пока его закроют
	err     error
	filter  domain.SessionFilter
	byMovie map[int32][]int32
	byHall  map[int32][]int32
}

func (f *fakeSessions) List(_ context.Context, flt domain.SessionFilter) ([]domain.AfishaSession, error) {
	f.filter = flt
	return []domain.AfishaSession{{Session: testSession}}, nil
}

func (f *fakeSessions) ByID(_ context.Context, id int32) (domain.Session, error) {
	f.loads.Add(1)
	if f.gate != nil {
		<-f.gate
	}
	if f.err != nil {
		return domain.Session{}, f.err
	}
	s := testSession
	s.ID = id
	return s, nil
}

func (f *fakeSessions) Update(_ context.Context, id int32, _ domain.SessionInput) (domain.Session, error) {
	s := testSession
	s.ID = id
	return s, f.err
}

func (f *fakeSessions) Delete(context.Context, int32) error { return f.err }

func (f *fakeSessions) IDsByMovie(_ context.Context, id int32) ([]int32, error) {
	return f.byMovie[id], nil
}

func (f *fakeSessions) IDsByHall(_ context.Context, id int32) ([]int32, error) {
	return f.byHall[id], nil
}

func (f *fakeHalls) Update(_ context.Context, id int32, in domain.HallInput) (domain.Hall, error) {
	return domain.Hall{ID: id, Name: in.Name, Type: in.Type}, nil
}

type fakeCache struct {
	mu      sync.Mutex
	items   map[int32]domain.Session
	getErr  error
	setErr  error
	delErr  error
	deleted []int32
}

func (f *fakeCache) Get(_ context.Context, id int32) (domain.Session, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getErr != nil {
		return domain.Session{}, false, f.getErr
	}
	s, ok := f.items[id]
	return s, ok, nil
}

func (f *fakeCache) Set(_ context.Context, s domain.Session) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setErr != nil {
		return f.setErr
	}
	f.items[s.ID] = s
	return nil
}

func (f *fakeCache) Delete(ctx context.Context, ids ...int32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if f.delErr != nil {
		return f.delErr
	}
	f.deleted = append(f.deleted, ids...)
	return nil
}

func (f *fakeCache) cached(id int32) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.items[id]
	return ok
}

func TestAfishaDay(t *testing.T) {
	svc, f := newTestService()
	// так дату отдаёт time.Parse: полночь по UTC
	day := time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)

	_, err := svc.Sessions(t.Context(), domain.SessionQuery{Day: day, MovieID: 2})

	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 11, 13, 0, 0, 0, 0, msk), f.sessions.filter.From, "сутки начинаются в полночь по Москве")
	assert.Equal(t, time.Date(2026, 11, 14, 0, 0, 0, 0, msk), f.sessions.filter.To)
	assert.Equal(t, int32(2), f.sessions.filter.MovieID)
}

func TestAfishaWeek(t *testing.T) {
	svc, f := newTestService()

	_, err := svc.Sessions(t.Context(), domain.SessionQuery{})

	require.NoError(t, err)
	assert.Equal(t, testNow, f.sessions.filter.From, "уже начавшиеся сеансы в афишу не попадают")
	assert.Equal(t, testNow.AddDate(0, 0, 7), f.sessions.filter.To)
}

func TestSessionFromCache(t *testing.T) {
	svc, f := newTestService()
	f.cache.items[4] = testSession

	got, err := svc.Session(t.Context(), 4)

	require.NoError(t, err)
	assert.Equal(t, testSession, got)
	assert.Zero(t, f.sessions.loads.Load(), "при попадании в кэш база не нужна")
	assert.Equal(t, []cacheLookup{{cache: "session_card", hit: true}}, f.metrics.lookups)
}

func TestSessionCacheMiss(t *testing.T) {
	svc, f := newTestService()

	got, err := svc.Session(t.Context(), 4)
	require.NoError(t, err)
	assert.Equal(t, testSession, got)
	assert.True(t, f.cache.cached(4), "загруженная карточка кладётся в кэш")

	_, err = svc.Session(t.Context(), 4)
	require.NoError(t, err)
	assert.Equal(t, int32(1), f.sessions.loads.Load(), "второй запрос уже из кэша")
	assert.Equal(t, []cacheLookup{{cache: "session_card"}, {cache: "session_card", hit: true}}, f.metrics.lookups)
}

func TestSessionNotFound(t *testing.T) {
	svc, f := newTestService()
	f.sessions.err = domain.ErrNotFound

	_, err := svc.Session(t.Context(), 99)

	require.ErrorIs(t, err, domain.ErrNotFound)
	assert.False(t, f.cache.cached(99))
}

func TestSessionWithoutRedis(t *testing.T) {
	svc, f := newTestService()
	f.cache.getErr = errRedisDown
	f.cache.setErr = errRedisDown

	got, err := svc.Session(t.Context(), 4)

	require.NoError(t, err, "без Redis карточка читается из базы")
	assert.Equal(t, testSession, got)
	assert.Contains(t, f.logs.String(), "session cache read failed")
	assert.NotContains(t, f.logs.String(), "session cache write failed", "после ошибки чтения запись не пробуем")
	assert.Equal(t, []cacheLookup{{cache: "session_card", err: errRedisDown}}, f.metrics.lookups)
}

func TestSessionCacheWriteFailure(t *testing.T) {
	svc, f := newTestService()
	f.cache.setErr = errRedisDown

	got, err := svc.Session(t.Context(), 4)

	require.NoError(t, err)
	assert.Equal(t, testSession, got)
	assert.Contains(t, f.logs.String(), "session cache write failed")
}

func TestSessionSingleflight(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, f := newTestService()
		f.sessions.gate = make(chan struct{})

		const clients = 20
		var wg sync.WaitGroup
		results := make([]domain.Session, clients)
		for i := range clients {
			wg.Go(func() {
				s, err := svc.Session(context.Background(), 4)
				assert.NoError(t, err)
				results[i] = s
			})
		}
		synctest.Wait() // все клиенты дошли до кэша, промахнулись и ждут загрузку
		close(f.sessions.gate)
		wg.Wait()

		assert.Equal(t, int32(1), f.sessions.loads.Load(), "20 одновременных промахов — один запрос в базу")
		for _, s := range results {
			assert.Equal(t, testSession, s)
		}
	})
}

func TestSessionClientGoneDuringLoad(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		svc, f := newTestService()
		f.sessions.gate = make(chan struct{})
		ctx, cancel := context.WithCancel(context.Background())

		done := make(chan error)
		go func() {
			_, err := svc.Session(ctx, 4)
			done <- err
		}()
		synctest.Wait()
		cancel()
		require.ErrorIs(t, <-done, context.Canceled, "ушедший клиент не ждёт базу")

		close(f.sessions.gate)
		synctest.Wait()
		assert.True(t, f.cache.cached(4), "загрузка доработала и заполнила кэш для следующих")
	})
}

func TestSessionChangesDropCard(t *testing.T) {
	svc, f := newTestService()

	_, err := svc.UpdateSession(t.Context(), 4, domain.SessionInput{})
	require.NoError(t, err)
	require.NoError(t, svc.DeleteSession(t.Context(), 5))

	assert.Equal(t, []int32{4, 5}, f.cache.deleted)
}

func TestFailedChangeKeepsCard(t *testing.T) {
	svc, f := newTestService()
	f.sessions.err = domain.ErrSessionHasTickets

	_, err := svc.UpdateSession(t.Context(), 4, domain.SessionInput{})
	require.ErrorIs(t, err, domain.ErrSessionHasTickets)
	require.ErrorIs(t, svc.DeleteSession(t.Context(), 4), domain.ErrSessionHasTickets)

	assert.Empty(t, f.cache.deleted)
}

func TestMovieAndHallChangesDropCards(t *testing.T) {
	svc, f := newTestService()
	f.sessions.byMovie = map[int32][]int32{2: {4, 5}}
	f.sessions.byHall = map[int32][]int32{1: {4, 5, 9}}

	_, err := svc.UpdateMovie(t.Context(), 2, domain.MovieInput{Title: "Кот"})
	require.NoError(t, err)
	assert.Equal(t, []int32{4, 5}, f.cache.deleted, "в карточке название и длительность фильма")

	f.cache.deleted = nil
	_, err = svc.UpdateHall(t.Context(), 1, domain.HallInput{Name: "Зал 1", Type: domain.Hall3D})
	require.NoError(t, err)
	assert.Equal(t, []int32{4, 5, 9}, f.cache.deleted, "в карточке название и тип зала")
}

func TestDropCardSurvivesCanceledRequest(t *testing.T) {
	svc, f := newTestService()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := svc.UpdateSession(ctx, 4, domain.SessionInput{})

	require.NoError(t, err)
	assert.Equal(t, []int32{4}, f.cache.deleted, "изменение в базе уже есть, кэш сбрасываем даже без клиента")
}

func TestDropCardFailureIsLogged(t *testing.T) {
	svc, f := newTestService()
	f.cache.delErr = errRedisDown

	_, err := svc.UpdateSession(t.Context(), 4, domain.SessionInput{})

	require.NoError(t, err, "сеанс уже изменён, ошибка Redis не должна превращаться в 500")
	assert.Contains(t, f.logs.String(), "session cache invalidation failed")
	assert.Equal(t, []string{"session_cache"}, f.metrics.syncFailed)
}
