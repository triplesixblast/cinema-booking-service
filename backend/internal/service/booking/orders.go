package booking

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func (s *Service) Orders(ctx context.Context, customerID int32, q domain.ListQuery) (domain.Page[domain.Order], error) {
	return s.orders.ListByCustomer(ctx, customerID, q)
}

// Refund возвращает заказ клиента. чужой заказ для него как будто не существует
func (s *Service) Refund(ctx context.Context, customerID, orderID int32) (domain.Order, error) {
	order, err := s.orders.ByID(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}
	if order.CustomerID != customerID {
		return domain.Order{}, fmt.Errorf("order %d belongs to another customer: %w", orderID, domain.ErrNotFound)
	}
	order, err = s.orders.Refund(ctx, orderID)
	if err != nil {
		return domain.Order{}, err
	}
	s.metrics.TicketsRefunded(len(order.Tickets))

	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), syncTimeout)
	defer cancel()
	s.syncRefund(bg, order)
	return order, nil
}

// возврат уже в postgres. если redis не ответил, места дольше покажутся проданными,
// пока sold не истечёт или его не сверит воркер
func (s *Service) syncRefund(ctx context.Context, order domain.Order) {
	seatIDs := order.SeatIDs()
	session := slog.Int("session_id", int(order.Session.ID))
	if err := s.sold.Remove(ctx, order.Session.ID, seatIDs); err != nil {
		s.log.WarnContext(ctx, "sold seats update failed", session, slog.Any("error", err))
		s.metrics.RedisSyncFailed("sold_seats")
	}
	if err := s.top.Remove(ctx, order.CreatedAt.In(s.loc), order.Session.Movie.ID, len(order.Tickets)); err != nil {
		s.log.WarnContext(ctx, "top movies update failed", session, slog.Any("error", err))
		s.metrics.RedisSyncFailed("top_movies")
	}
	s.publish(ctx, domain.SeatEvent{Type: domain.EventSeatReleased, SessionID: order.Session.ID, SeatIDs: seatIDs})
}
