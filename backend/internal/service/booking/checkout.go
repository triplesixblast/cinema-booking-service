package booking

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const (
	idempotencyPendingTTL = time.Minute
	idempotencyResultTTL  = 24 * time.Hour
	syncTimeout           = 3 * time.Second
)

// Checkout покупает места из корзины клиента. повтор с тем же ключом возвращает тот же заказ
func (s *Service) Checkout(ctx context.Context, in domain.CheckoutInput) (domain.Order, error) {
	in.SeatIDs = slices.Sorted(slices.Values(in.SeatIDs))
	fingerprint := fmt.Sprintf("%d:%v", in.SessionID, in.SeatIDs)

	rec, claimed, err := s.idempotency.Claim(ctx, in.CustomerID, in.IdempotencyKey, fingerprint, idempotencyPendingTTL)
	if err != nil {
		return domain.Order{}, err
	}
	if !claimed {
		return replay(rec, fingerprint)
	}

	order, err := s.buy(ctx, in)
	s.metrics.Checkout(err)

	// дальше redis трогаем, даже если клиент уже отключился
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), syncTimeout)
	defer cancel()
	if err != nil {
		// ничего не куплено, тот же ключ можно прислать ещё раз
		if err := s.idempotency.Forget(bg, in.CustomerID, in.IdempotencyKey); err != nil {
			s.log.WarnContext(ctx, "idempotency key release failed", slog.Any("error", err))
			s.metrics.RedisSyncFailed("idempotency")
		}
		return domain.Order{}, err
	}
	s.metrics.TicketsSold(len(order.Tickets))
	s.syncSold(bg, in, order)
	s.remember(bg, in, fingerprint, order)
	return order, nil
}

func replay(rec domain.IdempotencyRecord, fingerprint string) (domain.Order, error) {
	switch {
	case rec.Fingerprint != fingerprint:
		return domain.Order{}, domain.ErrIdempotencyKeyReused
	case len(rec.Response) == 0:
		return domain.Order{}, domain.ErrRequestInProgress
	}
	var order domain.Order
	if err := json.Unmarshal(rec.Response, &order); err != nil {
		return domain.Order{}, fmt.Errorf("decode saved checkout response: %w", err)
	}
	return order, nil
}

func (s *Service) buy(ctx context.Context, in domain.CheckoutInput) (domain.Order, error) {
	cart, ok, err := s.locks.Cart(ctx, in.CustomerID)
	if err != nil {
		return domain.Order{}, err
	}
	if !ok || cart.SessionID != in.SessionID || !slices.Equal(cartSeatIDs(cart), in.SeatIDs) {
		return domain.Order{}, domain.ErrLockExpired
	}
	holders, err := s.locks.Holders(ctx, in.SessionID, in.SeatIDs)
	if err != nil {
		return domain.Order{}, err
	}
	for _, id := range in.SeatIDs {
		if holders[id] != in.CustomerID {
			return domain.Order{}, domain.ErrLockExpired
		}
	}
	return s.orders.Buy(ctx, in.CustomerID, in.SessionID, in.SeatIDs)
}

// покупка уже в postgres, поэтому сбои redis только логируем:
// sold соберётся из базы заново, блокировки и корзина истекут сами
func (s *Service) syncSold(ctx context.Context, in domain.CheckoutInput, order domain.Order) {
	session := slog.Int("session_id", int(in.SessionID))
	if err := s.sold.Add(ctx, in.SessionID, in.SeatIDs); err != nil {
		s.log.WarnContext(ctx, "sold seats update failed", session, slog.Any("error", err))
		s.metrics.RedisSyncFailed("sold_seats")
	}
	released, err := s.locks.Release(ctx, in.CustomerID, in.SessionID)
	if err != nil {
		s.log.WarnContext(ctx, "seat locks release failed", session, slog.Any("error", err))
		s.metrics.RedisSyncFailed("seat_locks")
	}
	if err := s.top.Add(ctx, order.CreatedAt.In(s.loc), order.Session.Movie.ID, len(order.Tickets)); err != nil {
		s.log.WarnContext(ctx, "top movies update failed", session, slog.Any("error", err))
		s.metrics.RedisSyncFailed("top_movies")
	}

	// корзину могли поменять в другой вкладке, такие места освободились, а не продались
	released = slices.DeleteFunc(released, func(id int32) bool { return slices.Contains(in.SeatIDs, id) })
	s.publish(ctx, domain.SeatEvent{Type: domain.EventSeatSold, SessionID: in.SessionID, SeatIDs: in.SeatIDs})
	s.publish(ctx, domain.SeatEvent{Type: domain.EventSeatReleased, SessionID: in.SessionID, SeatIDs: released})
}

func (s *Service) remember(ctx context.Context, in domain.CheckoutInput, fingerprint string, order domain.Order) {
	resp, err := json.Marshal(order)
	if err == nil {
		rec := domain.IdempotencyRecord{Fingerprint: fingerprint, Response: resp}
		err = s.idempotency.Save(ctx, in.CustomerID, in.IdempotencyKey, rec, idempotencyResultTTL)
	}
	if err != nil {
		s.log.WarnContext(ctx, "idempotency result save failed", slog.Int("order_id", int(order.ID)), slog.Any("error", err))
		s.metrics.RedisSyncFailed("idempotency")
	}
}

func cartSeatIDs(cart domain.Cart) []int32 {
	ids := make([]int32, len(cart.Seats))
	for i, s := range cart.Seats {
		ids[i] = s.SeatID
	}
	return ids
}
