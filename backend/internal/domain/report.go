package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// Report — данные отчёта и текст запроса, который их выбрал
type Report[T any] struct {
	Data T
	SQL  string
}

type CustomerTicket struct {
	FullName  string
	OrderID   int32
	TicketID  int32
	SessionID int32
	SeatID    int32
	Price     decimal.Decimal
}

type MovieRevenue struct {
	ID          int32
	Title       string
	TicketsSold int64
	Revenue     decimal.Decimal
}

type CustomerContact struct {
	ID       int32
	FullName string
	Email    string
}

type HallRevenue struct {
	ID       int32
	Name     string
	Tickets  int64
	Revenue  decimal.Decimal
	AvgPrice decimal.Decimal
}

type SeatTypeSales struct {
	SeatType SeatType
	Sold     int64
	Revenue  decimal.Decimal
}

type TopCustomer struct {
	ID       int32
	FullName string
	Email    string
	Spent    decimal.Decimal
	Place    int64
}

type SessionOccupancy struct {
	SessionID int32
	Title     string
	Hall      string
	StartsAt  time.Time
	Occupancy decimal.Decimal
	FreeSeats int64
}

type PriceChange struct {
	ID        int32
	SessionID int32
	Title     string
	StartsAt  time.Time
	OldPrice  decimal.Decimal
	NewPrice  decimal.Decimal
	ChangedAt time.Time
}
