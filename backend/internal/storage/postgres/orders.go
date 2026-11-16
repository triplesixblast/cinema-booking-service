package postgres

import (
	"context"
	_ "embed"
	"fmt"
	"time"

	"github.com/shopspring/decimal"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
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

func (r *Orders) Refund(ctx context.Context, id int32) (domain.Order, error) {
	var order domain.Order
	err := r.db.WithTx(ctx, func(ctx context.Context) error {
		if err := r.db.queries(ctx).RefundOrder(ctx, id); err != nil {
			return mapError(err)
		}
		var err error
		order, err = r.ByID(ctx, id)
		return err
	})
	if err != nil {
		return domain.Order{}, fmt.Errorf("refund order %d: %w", id, err)
	}
	return order, nil
}

func (r *Orders) ByID(ctx context.Context, id int32) (domain.Order, error) {
	row, err := r.db.queries(ctx).GetOrder(ctx, id)
	if err != nil {
		return domain.Order{}, fmt.Errorf("get order %d: %w", id, mapError(err))
	}
	orders := []domain.Order{toOrder(row.ID, row.CustomerID, row.Status, row.CreatedAt, row.Total)}
	if err := r.attachTickets(ctx, orders); err != nil {
		return domain.Order{}, err
	}
	return orders[0], nil
}

// ListByCustomer — заказы клиента, новые первыми
func (r *Orders) ListByCustomer(ctx context.Context, customerID int32, q domain.ListQuery) (domain.Page[domain.Order], error) {
	rows, err := r.db.queries(ctx).ListCustomerOrders(ctx, sqlcgen.ListCustomerOrdersParams{
		CustomerID: customerID,
		RowLimit:   q.Limit,
		RowOffset:  q.Offset,
	})
	if err != nil {
		return domain.Page[domain.Order]{}, fmt.Errorf("list orders of customer %d: %w", customerID, mapError(err))
	}

	orders := make([]domain.Order, len(rows))
	var firstTotal int64
	for i, row := range rows {
		orders[i] = toOrder(row.ID, row.CustomerID, row.Status, row.CreatedAt, row.Total)
	}
	if len(rows) > 0 {
		firstTotal = rows[0].TotalCount
	}
	total, err := pageTotal(ctx, firstTotal, len(rows), q.Offset, func(ctx context.Context) (int64, error) {
		return r.db.queries(ctx).CountCustomerOrders(ctx, customerID)
	})
	if err != nil {
		return domain.Page[domain.Order]{}, fmt.Errorf("count orders of customer %d: %w", customerID, mapError(err))
	}
	if err := r.attachTickets(ctx, orders); err != nil {
		return domain.Page[domain.Order]{}, err
	}
	return domain.Page[domain.Order]{Items: orders, Total: total}, nil
}

// attachTickets дочитывает билеты и сеанс заказов одним запросом
func (r *Orders) attachTickets(ctx context.Context, orders []domain.Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]int32, len(orders))
	byID := make(map[int32]*domain.Order, len(orders))
	for i := range orders {
		ids[i] = orders[i].ID
		byID[orders[i].ID] = &orders[i]
	}
	rows, err := r.db.queries(ctx).ListOrderTickets(ctx, ids)
	if err != nil {
		return fmt.Errorf("list tickets of orders %v: %w", ids, mapError(err))
	}
	for i := range rows {
		row := &rows[i]
		order := byID[row.OrderID]
		order.Session = domain.Session{
			ID:       row.SessionID,
			StartsAt: row.StartsAt,
			Movie:    domain.SessionMovie{ID: row.MovieID, Title: row.Title, DurationMin: row.DurationMin, AgeRating: row.AgeRating},
			Hall:     domain.SessionHall{ID: row.HallID, Name: row.HallName, Type: domain.HallType(row.HallType)},
		}
		order.Tickets = append(order.Tickets, domain.Ticket{
			ID:       row.ID,
			SeatID:   row.SeatID,
			Row:      row.RowNum,
			Number:   row.SeatNum,
			SeatType: domain.SeatType(row.SeatType),
			Price:    row.Price.Decimal,
			Status:   domain.TicketStatus(row.Status),
		})
	}
	return nil
}

func toOrder(id, customerID int32, status sqlcgen.OrderStatus, createdAt time.Time, total decimal.Decimal) domain.Order {
	return domain.Order{
		ID:         id,
		CustomerID: customerID,
		Status:     domain.OrderStatus(status),
		CreatedAt:  createdAt,
		Total:      total,
	}
}
