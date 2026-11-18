package booking

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/shopspring/decimal"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	lockWindow     = time.Minute
	publishTimeout = 2 * time.Second
)

type SessionReader interface {
	Session(ctx context.Context, id int32) (domain.Session, error)
}

type SeatRepository interface {
	SessionSeats(ctx context.Context, sessionID int32) ([]domain.Seat, error)
	SoldSeatIDs(ctx context.Context, sessionID int32) ([]int32, error)
}

type SeatLocks interface {
	Lock(ctx context.Context, customerID int32, cart domain.Cart, ttl time.Duration) (domain.LockOutcome, error)
	Release(ctx context.Context, customerID, sessionID int32) ([]int32, error)
	Cart(ctx context.Context, customerID int32) (domain.Cart, bool, error)
	Holders(ctx context.Context, sessionID int32, seatIDs []int32) (map[int32]int32, error)
}

type SoldCache interface {
	Get(ctx context.Context, sessionID int32) ([]int32, bool, error)
	Set(ctx context.Context, sessionID int32, seatIDs []int32) error
	Add(ctx context.Context, sessionID int32, seatIDs []int32) error
	Remove(ctx context.Context, sessionID int32, seatIDs []int32) error
}

type OrderRepository interface {
	Buy(ctx context.Context, customerID, sessionID int32, seatIDs []int32) (domain.Order, error)
	ByID(ctx context.Context, id int32) (domain.Order, error)
	ListByCustomer(ctx context.Context, customerID int32, q domain.ListQuery) (domain.Page[domain.Order], error)
	Refund(ctx context.Context, id int32) (domain.Order, error)
}

type IdempotencyStore interface {
	Claim(ctx context.Context, customerID int32, key, fingerprint string, ttl time.Duration) (domain.IdempotencyRecord, bool, error)
	Save(ctx context.Context, customerID int32, key string, rec domain.IdempotencyRecord, ttl time.Duration) error
	Forget(ctx context.Context, customerID int32, key string) error
}

type TopMovies interface {
	Add(ctx context.Context, day time.Time, movieID int32, tickets int) error
	Remove(ctx context.Context, day time.Time, movieID int32, tickets int) error
}

type RateLimiter interface {
	Allow(ctx context.Context, name string, limit int64, window time.Duration) (bool, time.Duration, error)
}

type EventPublisher interface {
	Publish(ctx context.Context, ev domain.SeatEvent) error
}

type Metrics interface {
	SeatLock(err error)
	Checkout(err error)
	TicketsSold(n int)
	TicketsRefunded(n int)
	CacheLookup(cache string, hit bool, err error)
	RedisSyncFailed(op string)
}

type Deps struct {
	Sessions    SessionReader
	Seats       SeatRepository
	Orders      OrderRepository
	Locks       SeatLocks
	Sold        SoldCache
	Limiter     RateLimiter
	Events      EventPublisher
	Idempotency IdempotencyStore
	Top         TopMovies
	Metrics     Metrics
	LockTTL     time.Duration
	LockLimit   int64 // попыток в минуту
	Location    *time.Location
	Now         func() time.Time // nil — time.Now
	Log         *slog.Logger
}

type Service struct {
	sessions    SessionReader
	seats       SeatRepository
	orders      OrderRepository
	locks       SeatLocks
	sold        SoldCache
	limiter     RateLimiter
	events      EventPublisher
	idempotency IdempotencyStore
	top         TopMovies
	metrics     Metrics
	lockTTL     time.Duration
	lockLimit   int64
	loc         *time.Location
	now         func() time.Time
	log         *slog.Logger
}

func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{
		sessions:    d.Sessions,
		seats:       d.Seats,
		orders:      d.Orders,
		locks:       d.Locks,
		sold:        d.Sold,
		limiter:     d.Limiter,
		events:      d.Events,
		idempotency: d.Idempotency,
		top:         d.Top,
		metrics:     d.Metrics,
		lockTTL:     d.LockTTL,
		lockLimit:   d.LockLimit,
		loc:         d.Location,
		now:         d.Now,
		log:         d.Log,
	}
}

func (s *Service) SeatMap(ctx context.Context, sessionID, customerID int32) ([]domain.SeatState, error) {
	seats, err := s.seats.SessionSeats(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	sold, err := s.soldSeats(ctx, sessionID)
	if err != nil {
		return nil, err
	}
	ids := make([]int32, len(seats))
	for i, seat := range seats {
		ids[i] = seat.ID
	}
	holders, err := s.locks.Holders(ctx, sessionID, ids)
	if err != nil {
		return nil, err
	}
	return seatStates(seats, sold, holders, customerID), nil
}

// Lock заменяет корзину клиента новым набором мест: свои места продлеваются, остальные освобождаются
func (s *Service) Lock(ctx context.Context, customerID, sessionID int32, seatIDs []int32) (_ domain.Cart, err error) {
	defer func() { s.metrics.SeatLock(err) }()

	allowed, retryAfter, err := s.limiter.Allow(ctx, fmt.Sprintf("lock:customer:%d", customerID), s.lockLimit, lockWindow)
	if err != nil {
		return domain.Cart{}, err
	}
	if !allowed {
		return domain.Cart{}, &domain.RateLimitError{RetryAfter: retryAfter}
	}

	session, err := s.sessions.Session(ctx, sessionID)
	if err != nil {
		return domain.Cart{}, err
	}
	if !session.StartsAt.After(s.now()) {
		return domain.Cart{}, domain.ErrSessionStarted
	}

	cart, err := s.cartFor(ctx, sessionID, seatIDs)
	if err != nil {
		return domain.Cart{}, err
	}
	out, err := s.locks.Lock(ctx, customerID, cart, s.lockTTL)
	if err != nil {
		return domain.Cart{}, err
	}
	if len(out.Taken) > 0 {
		return domain.Cart{}, &domain.SeatsUnavailableError{Err: domain.ErrSeatLocked, SeatIDs: out.Taken}
	}
	cart.ExpiresAt = s.now().Add(s.lockTTL).In(s.loc)

	s.publish(ctx, domain.SeatEvent{Type: domain.EventSeatReleased, SessionID: out.ReleasedSession, SeatIDs: out.Released})
	s.publish(ctx, domain.SeatEvent{Type: domain.EventSeatLocked, SessionID: sessionID, SeatIDs: out.Locked})
	return cart, nil
}

func (s *Service) Unlock(ctx context.Context, customerID, sessionID int32) error {
	released, err := s.locks.Release(ctx, customerID, sessionID)
	if err != nil {
		return err
	}
	s.publish(ctx, domain.SeatEvent{Type: domain.EventSeatReleased, SessionID: sessionID, SeatIDs: released})
	return nil
}

func (s *Service) Cart(ctx context.Context, customerID int32) (domain.Cart, bool, error) {
	cart, ok, err := s.locks.Cart(ctx, customerID)
	if err != nil || !ok {
		return domain.Cart{}, false, err
	}
	cart.ExpiresAt = cart.ExpiresAt.In(s.loc)
	return cart, true, nil
}

func (s *Service) cartFor(ctx context.Context, sessionID int32, seatIDs []int32) (domain.Cart, error) {
	seats, err := s.seats.SessionSeats(ctx, sessionID)
	if err != nil {
		return domain.Cart{}, err
	}
	prices := make(map[int32]decimal.Decimal, len(seats))
	for _, seat := range seats {
		prices[seat.ID] = seat.Price
	}
	sold, err := s.soldSeats(ctx, sessionID)
	if err != nil {
		return domain.Cart{}, err
	}

	cart := domain.Cart{SessionID: sessionID, Seats: make([]domain.CartSeat, 0, len(seatIDs))}
	var taken []int32
	for _, id := range slices.Sorted(slices.Values(seatIDs)) {
		price, ok := prices[id]
		if !ok {
			return domain.Cart{}, domain.ErrSeatNotInHall
		}
		if sold[id] {
			taken = append(taken, id)
		}
		cart.Seats = append(cart.Seats, domain.CartSeat{SeatID: id, Price: price})
	}
	if len(taken) > 0 {
		return domain.Cart{}, &domain.SeatsUnavailableError{Err: domain.ErrSeatTaken, SeatIDs: taken}
	}
	return cart, nil
}

func (s *Service) soldSeats(ctx context.Context, sessionID int32) (map[int32]bool, error) {
	ids, ok, err := s.sold.Get(ctx, sessionID)
	s.metrics.CacheLookup("sold_seats", ok, err)
	if err != nil {
		return nil, err
	}
	if !ok {
		if ids, err = s.seats.SoldSeatIDs(ctx, sessionID); err != nil {
			return nil, err
		}
		if err := s.sold.Set(ctx, sessionID, ids); err != nil {
			s.log.WarnContext(ctx, "sold seats cache write failed", slog.Int("session_id", int(sessionID)), slog.Any("error", err))
		}
	}
	sold := make(map[int32]bool, len(ids))
	for _, id := range ids {
		sold[id] = true
	}
	return sold, nil
}

// места уже изменились, поэтому ошибку публикации только логируем
func (s *Service) publish(ctx context.Context, ev domain.SeatEvent) {
	if len(ev.SeatIDs) == 0 {
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), publishTimeout)
	defer cancel()
	if err := s.events.Publish(ctx, ev); err != nil {
		s.syncFailed(ctx, "seat_events", "seat event publish failed", err,
			slog.String("type", string(ev.Type)), slog.Int("session_id", int(ev.SessionID)))
	}
}

// syncFailed пишет в лог и в метрику одну и ту же метку op
func (s *Service) syncFailed(ctx context.Context, op, msg string, err error, attrs ...slog.Attr) {
	attrs = append(attrs, slog.String("op", op), slog.Any("error", err))
	s.log.LogAttrs(ctx, slog.LevelWarn, msg, attrs...)
	s.metrics.RedisSyncFailed(op)
}

// проданное место остаётся проданным, даже если его блокировку ещё не сняли
func seatStates(seats []domain.Seat, sold map[int32]bool, holders map[int32]int32, me int32) []domain.SeatState {
	states := make([]domain.SeatState, len(seats))
	for i, seat := range seats {
		holder, held := holders[seat.ID]
		status := domain.SeatFree
		switch {
		case sold[seat.ID]:
			status = domain.SeatSold
		case held && holder == me:
			status = domain.SeatMine
		case held:
			status = domain.SeatLocked
		}
		states[i] = domain.SeatState{Seat: seat, Status: status}
	}
	return states
}
