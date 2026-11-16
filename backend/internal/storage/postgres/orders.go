package postgres

import (
	"context"
	_ "embed"
	"fmt"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

//go:embed sql/buy_tickets.sql
var buyTicketsSQL string

type Orders struct {
	db *DB
}

func NewOrders(db *DB) *Orders {
	return &Orders{db: db}
}

// Buy вызывает buy_tickets и читает созданный заказ в той же транзакции
func (r *Orders) Buy(ctx context.Context, customerID, sessionID int32, seatIDs []int32) (domain.Order, error) {
	var order domain.Order
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		var orderID int32
		if err := r.db.conn(ctx).QueryRow(ctx, buyTicketsSQL, customerID, sessionID, seatIDs).Scan(&orderID); err != nil {
			return mapError(err)
		}
		var err error
		order, err = r.ByID(ctx, orderID)
		return err
	})
	if err != nil {
		return domain.Order{}, fmt.Errorf("buy tickets for session %d: %w", sessionID, err)
	}
	return order, nil
}

func (r *Orders) ByID(ctx context.Context, id int32) (domain.Order, error) {
	q := r.db.queries(ctx)
	row, err := q.GetOrder(ctx, id)
	if err != nil {
		return domain.Order{}, fmt.Errorf("get order %d: %w", id, mapError(err))
	}
	tickets, err := q.ListOrderTickets(ctx, id)
	if err != nil {
		return domain.Order{}, fmt.Errorf("list tickets of order %d: %w", id, mapError(err))
	}
	order := domain.Order{
		ID:         row.ID,
		CustomerID: row.CustomerID,
		Status:     domain.OrderStatus(row.Status),
		CreatedAt:  row.CreatedAt,
		Total:      row.Total,
		Tickets:    make([]domain.Ticket, len(tickets)),
	}
	for i, t := range tickets {
		order.Tickets[i] = domain.Ticket{
			ID:        t.ID,
			SessionID: t.SessionID,
			SeatID:    t.SeatID,
			Row:       t.RowNum,
			Number:    t.SeatNum,
			SeatType:  domain.SeatType(t.SeatType),
			Price:     t.Price.Decimal,
			Status:    domain.TicketStatus(t.Status),
		}
	}
	return order, nil
}
