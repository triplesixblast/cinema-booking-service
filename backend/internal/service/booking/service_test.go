package booking

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	me      int32 = 5
	other   int32 = 9
	movieID int32 = 11
	lockTTL       = 10 * time.Minute
)

var (
	msk     = time.FixedZone("MSK", 3*3600)
	testNow = time.Date(2026, 11, 12, 15, 30, 0, 0, msk)

	hallSeats = []domain.Seat{
		{ID: 1, Row: 1, Number: 1, Type: domain.SeatStandard, Price: decimal.RequireFromString("300")},
		{ID: 2, Row: 1, Number: 2, Type: domain.SeatStandard, Price: decimal.RequireFromString("300")},
		{ID: 3, Row: 2, Number: 1, Type: domain.SeatVIP, Price: decimal.RequireFromString("450")},
		{ID: 4, Row: 2, Number: 2, Type: domain.SeatSofa, Price: decimal.RequireFromString("660")},
	}
	errRedisDown = errors.New("redis: connection refused")
)

type fakeSessions struct {
	startsAt time.Time
	err      error
}

func (f *fakeSessions) Session(_ context.Context, id int32) (domain.Session, error) {
	return domain.Session{ID: id, StartsAt: f.startsAt, Movie: domain.SessionMovie{ID: movieID}}, f.err
}

type fakeSeats struct {
	sold      []int32
	soldLoads int
}

func (f *fakeSeats) SessionSeats(context.Context, int32) ([]domain.Seat, error) {
	return hallSeats, nil
}

func (f *fakeSeats) SoldSeatIDs(context.Context, int32) ([]int32, error) {
	f.soldLoads++
	return f.sold, nil
}

type fakeLocks struct {
	out        domain.LockOutcome
	holders    map[int32]int32
	released   []int32
	releaseErr error
	cart       domain.Cart
	hasCart    bool

	locked   *domain.Cart
	ttl      time.Duration
	customer int32
}

func (f *fakeLocks) Lock(_ context.Context, customerID int32, cart domain.Cart, ttl time.Duration) (domain.LockOutcome, error) {
	f.customer, f.locked, f.ttl = customerID, &cart, ttl
	return f.out, nil
}

func (f *fakeLocks) Release(_ context.Context, customerID, _ int32) ([]int32, error) {
	f.customer = customerID
	return f.released, f.releaseErr
}

func (f *fakeLocks) Cart(context.Context, int32) (domain.Cart, bool, error) {
	return f.cart, f.hasCart, nil
}

func (f *fakeLocks) Holders(context.Context, int32, []int32) (map[int32]int32, error) {
	return f.holders, nil
}

type fakeSold struct {
	ids       []int32
	cached    bool
	setErr    error
	set       []int32
	addErr    error
	added     []int32
	removeErr error
	removed   []int32
}

func (f *fakeSold) Remove(_ context.Context, _ int32, ids []int32) error {
	f.removed = ids
	return f.removeErr
}

func (f *fakeSold) Add(_ context.Context, _ int32, ids []int32) error {
	f.added = ids
	return f.addErr
}

func (f *fakeSold) Get(context.Context, int32) ([]int32, bool, error) {
	return f.ids, f.cached, nil
}

func (f *fakeSold) Set(_ context.Context, _ int32, ids []int32) error {
	f.set = ids
	return f.setErr
}

type fakeLimiter struct {
	denied     bool
	retryAfter time.Duration
	name       string
	limit      int64
}

func (f *fakeLimiter) Allow(_ context.Context, name string, limit int64, _ time.Duration) (bool, time.Duration, error) {
	f.name, f.limit = name, limit
	if f.denied {
		return false, f.retryAfter, nil
	}
	return true, 0, nil
}

type fakeEvents struct {
	err    error
	events []domain.SeatEvent
}

func (f *fakeEvents) Publish(_ context.Context, ev domain.SeatEvent) error {
	f.events = append(f.events, ev)
	return f.err
}

type cacheLookup struct {
	cache string
	hit   bool
	err   error
}

type fakeMetrics struct {
	locks      []error
	checkouts  []error
	sold       int
	refunded   int
	lookups    []cacheLookup
	syncFailed []string
}

func (f *fakeMetrics) SeatLock(err error)        { f.locks = append(f.locks, err) }
func (f *fakeMetrics) Checkout(err error)        { f.checkouts = append(f.checkouts, err) }
func (f *fakeMetrics) TicketsSold(n int)         { f.sold += n }
func (f *fakeMetrics) TicketsRefunded(n int)     { f.refunded += n }
func (f *fakeMetrics) RedisSyncFailed(op string) { f.syncFailed = append(f.syncFailed, op) }

func (f *fakeMetrics) CacheLookup(cache string, hit bool, err error) {
	f.lookups = append(f.lookups, cacheLookup{cache, hit, err})
}

type fixture struct {
	sessions *fakeSessions
	seats    *fakeSeats
	orders   *fakeOrders
	locks    *fakeLocks
	sold     *fakeSold
	limiter  *fakeLimiter
	events   *fakeEvents
	idem     *fakeIdempotency
	top      *fakeTop
	metrics  *fakeMetrics
	logs     *bytes.Buffer
}

func newFixture() *fixture {
	return &fixture{
		sessions: &fakeSessions{startsAt: testNow.Add(time.Hour)},
		seats:    &fakeSeats{},
		orders:   &fakeOrders{},
		locks:    &fakeLocks{},
		sold:     &fakeSold{cached: true},
		limiter:  &fakeLimiter{},
		events:   &fakeEvents{},
		idem:     &fakeIdempotency{},
		top:      &fakeTop{},
		metrics:  &fakeMetrics{},
		logs:     &bytes.Buffer{},
	}
}

func (f *fixture) service() *Service {
	return NewService(Deps{
		Sessions:    f.sessions,
		Seats:       f.seats,
		Orders:      f.orders,
		Locks:       f.locks,
		Sold:        f.sold,
		Limiter:     f.limiter,
		Events:      f.events,
		Idempotency: f.idem,
		Top:         f.top,
		Metrics:     f.metrics,
		LockTTL:     lockTTL,
		LockLimit:   5,
		Location:    msk,
		Now:         func() time.Time { return testNow },
		Log:         slog.New(slog.NewTextHandler(f.logs, nil)),
	})
}

func TestSeatStates(t *testing.T) {
	sold := map[int32]bool{1: true}
	holders := map[int32]int32{1: other, 2: me, 3: other}

	statuses := func(viewer int32) []domain.SeatStatus {
		var out []domain.SeatStatus
		for _, s := range seatStates(hallSeats, sold, holders, viewer) {
			out = append(out, s.Status)
		}
		return out
	}

	assert.Equal(t, []domain.SeatStatus{domain.SeatSold, domain.SeatMine, domain.SeatLocked, domain.SeatFree}, statuses(me),
		"проданное место не показывается занятым, даже если блокировка ещё висит")
	assert.Equal(t, []domain.SeatStatus{domain.SeatSold, domain.SeatLocked, domain.SeatMine, domain.SeatFree}, statuses(other))
	assert.Equal(t, []domain.SeatStatus{domain.SeatSold, domain.SeatLocked, domain.SeatLocked, domain.SeatFree}, statuses(0),
		"у гостя своих мест нет")
}

func TestSeatMap(t *testing.T) {
	f := newFixture()
	f.sold.ids = []int32{4}
	f.locks.holders = map[int32]int32{1: me}

	states, err := f.service().SeatMap(t.Context(), 7, me)

	require.NoError(t, err)
	require.Len(t, states, len(hallSeats))
	assert.Equal(t, domain.SeatMine, states[0].Status)
	assert.Equal(t, domain.SeatFree, states[1].Status)
	assert.Equal(t, domain.SeatSold, states[3].Status)
	assert.Equal(t, "660", states[3].Price.String())
	assert.Zero(t, f.seats.soldLoads, "проданные места взяты из кэша")
	assert.Equal(t, []cacheLookup{{cache: "sold_seats", hit: true}}, f.metrics.lookups)
}

func TestSoldSeatsWarmUp(t *testing.T) {
	f := newFixture()
	f.sold.cached = false
	f.seats.sold = []int32{2, 3}
	f.sold.setErr = errRedisDown

	states, err := f.service().SeatMap(t.Context(), 7, me)

	require.NoError(t, err, "не удалось записать кэш — схема всё равно строится")
	assert.Equal(t, 1, f.seats.soldLoads)
	assert.Equal(t, []int32{2, 3}, f.sold.set)
	assert.Equal(t, domain.SeatSold, states[1].Status)
	assert.Contains(t, f.logs.String(), "sold seats cache write failed")
	assert.Equal(t, []cacheLookup{{cache: "sold_seats", hit: false}}, f.metrics.lookups)
	assert.Empty(t, f.metrics.syncFailed, "кэш заполняли, а не догоняли изменение")
}

func TestLock(t *testing.T) {
	f := newFixture()
	f.locks.out = domain.LockOutcome{Locked: []int32{3}, Released: []int32{8}, ReleasedSession: 6}

	cart, err := f.service().Lock(t.Context(), me, 7, []int32{3, 1})

	require.NoError(t, err)
	assert.Equal(t, "lock:customer:5", f.limiter.name)
	assert.Equal(t, int64(5), f.limiter.limit)
	assert.Equal(t, me, f.locks.customer)
	assert.Equal(t, lockTTL, f.locks.ttl)

	assert.Equal(t, int32(7), cart.SessionID)
	require.Len(t, cart.Seats, 2)
	assert.Equal(t, int32(1), cart.Seats[0].SeatID, "места по порядку")
	assert.Equal(t, "300", cart.Seats[0].Price.String())
	assert.Equal(t, "450", cart.Seats[1].Price.String())
	assert.Equal(t, "750", cart.Total().String())
	assert.Equal(t, testNow.Add(lockTTL), cart.ExpiresAt)
	assert.Equal(t, cart.Seats, f.locks.locked.Seats, "в Redis уходят те же места и цены")

	assert.Equal(t, []domain.SeatEvent{
		{Type: domain.EventSeatReleased, SessionID: 6, SeatIDs: []int32{8}},
		{Type: domain.EventSeatLocked, SessionID: 7, SeatIDs: []int32{3}},
	}, f.events.events, "место 1 уже было за клиентом, о нём не сообщаем")
	assert.Equal(t, []error{nil}, f.metrics.locks)
}

func TestLockRateLimited(t *testing.T) {
	f := newFixture()
	f.limiter.denied, f.limiter.retryAfter = true, 42*time.Second

	_, err := f.service().Lock(t.Context(), me, 7, []int32{1})

	var rl *domain.RateLimitError
	require.ErrorAs(t, err, &rl)
	require.ErrorIs(t, err, domain.ErrTooManyRequests)
	assert.Equal(t, 42*time.Second, rl.RetryAfter)
	assert.Nil(t, f.locks.locked)
	assert.Equal(t, []error{err}, f.metrics.locks)
}

func TestLockRejected(t *testing.T) {
	tests := []struct {
		name    string
		seats   []int32
		prepare func(*fixture)
		wantErr error
		wantIDs []int32
		reached bool // дошло ли до Redis
	}{
		{
			name:    "сеанса нет",
			seats:   []int32{1},
			prepare: func(f *fixture) { f.sessions.err = domain.ErrNotFound },
			wantErr: domain.ErrNotFound,
		},
		{
			name:    "сеанс начался",
			seats:   []int32{1},
			prepare: func(f *fixture) { f.sessions.startsAt = testNow },
			wantErr: domain.ErrSessionStarted,
		},
		{
			name:    "место из другого зала",
			seats:   []int32{1, 99},
			prepare: func(*fixture) {},
			wantErr: domain.ErrSeatNotInHall,
		},
		{
			name:    "место продано",
			seats:   []int32{1, 2, 3},
			prepare: func(f *fixture) { f.sold.ids = []int32{3, 2} },
			wantErr: domain.ErrSeatTaken,
			wantIDs: []int32{2, 3},
		},
		{
			name:    "место держит другой покупатель",
			seats:   []int32{1, 2},
			prepare: func(f *fixture) { f.locks.out = domain.LockOutcome{Taken: []int32{2}} },
			wantErr: domain.ErrSeatLocked,
			wantIDs: []int32{2},
			reached: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture()
			tt.prepare(f)

			_, err := f.service().Lock(t.Context(), me, 7, tt.seats)

			require.ErrorIs(t, err, tt.wantErr)
			if tt.wantIDs != nil {
				var ue *domain.SeatsUnavailableError
				require.ErrorAs(t, err, &ue)
				assert.Equal(t, tt.wantIDs, ue.SeatIDs)
			}
			assert.Equal(t, tt.reached, f.locks.locked != nil)
			assert.Empty(t, f.events.events)
			assert.Equal(t, []error{err}, f.metrics.locks)
		})
	}
}

func TestLockPublishFailure(t *testing.T) {
	f := newFixture()
	f.locks.out = domain.LockOutcome{Locked: []int32{1}}
	f.events.err = errRedisDown

	cart, err := f.service().Lock(t.Context(), me, 7, []int32{1})

	require.NoError(t, err, "места уже за клиентом, ошибка рассылки запрос не ломает")
	assert.Len(t, cart.Seats, 1)
	assert.Contains(t, f.logs.String(), "seat event publish failed")
	assert.Equal(t, []string{"seat_events"}, f.metrics.syncFailed)
	assert.Equal(t, []error{nil}, f.metrics.locks)
}

func TestUnlock(t *testing.T) {
	f := newFixture()
	f.locks.released = []int32{1, 2}

	require.NoError(t, f.service().Unlock(t.Context(), me, 7))

	assert.Equal(t, me, f.locks.customer)
	assert.Equal(t, []domain.SeatEvent{{Type: domain.EventSeatReleased, SessionID: 7, SeatIDs: []int32{1, 2}}}, f.events.events)

	f.events.events, f.locks.released = nil, []int32{}
	require.NoError(t, f.service().Unlock(t.Context(), me, 7))
	assert.Empty(t, f.events.events, "нечего освобождать — нечего и рассылать")
}

func TestCart(t *testing.T) {
	f := newFixture()
	expires := time.Date(2026, 11, 12, 12, 40, 0, 0, time.UTC)
	f.locks.cart, f.locks.hasCart = domain.Cart{SessionID: 7, ExpiresAt: expires}, true

	cart, ok, err := f.service().Cart(t.Context(), me)

	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "2026-11-12T15:40:00+03:00", cart.ExpiresAt.Format(time.RFC3339), "время в поясе кинотеатра")

	f.locks.hasCart = false
	_, ok, err = f.service().Cart(t.Context(), me)
	require.NoError(t, err)
	assert.False(t, ok)
}
