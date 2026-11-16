package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type OrderStatus string

const (
	OrderPending   OrderStatus = "pending"
	OrderPaid      OrderStatus = "paid"
	OrderCancelled OrderStatus = "cancelled"
	OrderRefunded  OrderStatus = "refunded"
)

type TicketStatus string

const (
	TicketActive   TicketStatus = "active"
	TicketRefunded TicketStatus = "refunded"
)

type Order struct {
	ID         int32
	CustomerID int32
	Status     OrderStatus
	CreatedAt  time.Time
	Total      decimal.Decimal
	Tickets    []Ticket
}

type Ticket struct {
	ID        int32
	SessionID int32
	SeatID    int32
	Row       int32
	Number    int32
	SeatType  SeatType
	Price     decimal.Decimal
	Status    TicketStatus
}

// CheckoutInput — оплата корзины. повтор с тем же IdempotencyKey вернёт тот же заказ
type CheckoutInput struct {
	CustomerID     int32
	IdempotencyKey string
	SessionID      int32
	SeatIDs        []int32
}

// IdempotencyRecord — запрос, уже пришедший с этим ключом. Response пуст, пока он выполняется
type IdempotencyRecord struct {
	Fingerprint string
	Response    []byte
}
