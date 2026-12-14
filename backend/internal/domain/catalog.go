package domain

type Genre struct {
	ID   int32
	Name string
}

type Movie struct {
	ID          int32
	Title       string
	DurationMin int32
	AgeRating   string
	ReleaseYear int32 // 0 — год не указан
	Description string
	PosterURL   string
	Genres      []Genre
}

// MovieTickets — сколько билетов на фильм продано за период
type MovieTickets struct {
	MovieID int32
	Tickets int64
}

type TopMovie struct {
	Movie   Movie
	Tickets int64
}

type MovieInput struct {
	Title       string
	DurationMin int32
	AgeRating   string
	ReleaseYear int32
	Description string
	PosterURL   string
	GenreIDs    []int32
}

type HallType string

const (
	Hall2D   HallType = "2D"
	Hall3D   HallType = "3D"
	HallIMAX HallType = "IMAX"
)

type SeatType string

const (
	SeatStandard SeatType = "standard"
	SeatVIP      SeatType = "vip"
	SeatSofa     SeatType = "sofa"
)

type Hall struct {
	ID        int32
	Name      string
	Type      HallType
	SeatCount int32
}

type HallInput struct {
	Name string
	Type HallType
}

type SeatRow struct {
	Seats int32
	Type  SeatType
}

type CustomerUpdate struct {
	FullName string
	Email    string
	Phone    string
	Role     Role
}

type ListQuery struct {
	Search string
	Limit  int32
	Offset int32
}

type Page[T any] struct {
	Items []T
	Total int64
}
