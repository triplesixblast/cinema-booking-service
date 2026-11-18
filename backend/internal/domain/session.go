package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

type Session struct {
	ID        int32
	StartsAt  time.Time
	BasePrice decimal.Decimal
	Movie     SessionMovie
	Hall      SessionHall
}

// AfishaSession — сеанс в афише вместе с числом свободных мест
type AfishaSession struct {
	Session
	FreeSeats int32
}

// EndsAt — конец фильма, без 15 минут на уборку зала
func (s Session) EndsAt() time.Time {
	return s.StartsAt.Add(time.Duration(s.Movie.DurationMin) * time.Minute)
}

type SessionMovie struct {
	ID          int32
	Title       string
	DurationMin int32
	AgeRating   string
}

type SessionHall struct {
	ID   int32
	Name string
	Type HallType
}

type SessionInput struct {
	MovieID   int32
	HallID    int32
	StartsAt  time.Time
	BasePrice decimal.Decimal
}

// SessionQuery — фильтр афиши. нулевой Day — неделя начиная с текущего момента
type SessionQuery struct {
	Day     time.Time
	MovieID int32
}

type SessionFilter struct {
	From    time.Time
	To      time.Time
	MovieID int32
}
