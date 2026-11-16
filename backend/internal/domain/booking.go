package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type Seat struct {
	ID     int32
	Row    int32
	Number int32
	Type   SeatType
	Price  decimal.Decimal
}

type SeatStatus string

const (
	SeatFree   SeatStatus = "free"
	SeatSold   SeatStatus = "sold"
	SeatLocked SeatStatus = "locked" // место держит другой покупатель
	SeatMine   SeatStatus = "mine"
)

type SeatState struct {
	Seat
	Status SeatStatus
}

// Cart — места, которые клиент держит на время оплаты. корзина у клиента одна
type Cart struct {
	SessionID int32
	Seats     []CartSeat
	ExpiresAt time.Time
}

type CartSeat struct {
	SeatID int32
	Price  decimal.Decimal
}

func (c Cart) Total() decimal.Decimal {
	total := decimal.Zero
	for _, s := range c.Seats {
		total = total.Add(s.Price)
	}
	return total
}

// LockOutcome — итог блокировки. если Taken не пуст, ничего не заблокировано
type LockOutcome struct {
	Taken           []int32 // места, которые держат другие покупатели
	Locked          []int32 // места, которых у клиента раньше не было
	Released        []int32 // места из прежней корзины, которые больше не нужны
	ReleasedSession int32
}

type SeatEventType string

const (
	EventSeatLocked   SeatEventType = "seat_locked"
	EventSeatReleased SeatEventType = "seat_released"
	EventSeatSold     SeatEventType = "seat_sold"
)

// SeatEvent — изменение схемы зала, которое увидят все зрители сеанса
type SeatEvent struct {
	Type      SeatEventType
	SessionID int32
	SeatIDs   []int32
}
