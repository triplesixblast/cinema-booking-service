package catalog

import (
	"context"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type MovieRepository interface {
	List(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Movie], error)
	ByID(ctx context.Context, id int32) (domain.Movie, error)
	ByIDs(ctx context.Context, ids []int32) ([]domain.Movie, error)
	Create(ctx context.Context, in domain.MovieInput) (domain.Movie, error)
	Update(ctx context.Context, id int32, in domain.MovieInput) (domain.Movie, error)
	Delete(ctx context.Context, id int32) error
}

type GenreRepository interface {
	List(ctx context.Context) ([]domain.Genre, error)
	ByID(ctx context.Context, id int32) (domain.Genre, error)
	Create(ctx context.Context, name string) (domain.Genre, error)
	Update(ctx context.Context, id int32, name string) (domain.Genre, error)
	Delete(ctx context.Context, id int32) error
}

type HallRepository interface {
	List(ctx context.Context) ([]domain.Hall, error)
	ByID(ctx context.Context, id int32) (domain.Hall, error)
	Create(ctx context.Context, in domain.HallInput, rows []domain.SeatRow) (domain.Hall, error)
	Update(ctx context.Context, id int32, in domain.HallInput) (domain.Hall, error)
	Delete(ctx context.Context, id int32) error
}

type CustomerRepository interface {
	List(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Customer], error)
	ByID(ctx context.Context, id int32) (domain.Customer, error)
	Update(ctx context.Context, id int32, in domain.CustomerUpdate) (domain.Customer, error)
	Delete(ctx context.Context, id int32) error
}

type Metrics interface {
	CacheLookup(cache string, hit bool, err error)
	RedisSyncFailed(op string)
}

type Deps struct {
	Movies    MovieRepository
	Genres    GenreRepository
	Halls     HallRepository
	Customers CustomerRepository
	Sessions  SessionRepository
	Cache     SessionCache
	Top       TopMovies
	Metrics   Metrics
	Location  *time.Location   // пояс кинотеатра: в нём считаются границы суток в афише
	Now       func() time.Time // nil — time.Now
	Log       *slog.Logger
}

type Service struct {
	movies    MovieRepository
	genres    GenreRepository
	halls     HallRepository
	customers CustomerRepository
	sessions  SessionRepository
	cache     SessionCache
	top       TopMovies
	metrics   Metrics
	loc       *time.Location
	now       func() time.Time
	log       *slog.Logger
	flight    singleflight.Group
}

func NewService(d Deps) *Service {
	if d.Now == nil {
		d.Now = time.Now
	}
	return &Service{
		movies:    d.Movies,
		genres:    d.Genres,
		halls:     d.Halls,
		customers: d.Customers,
		sessions:  d.Sessions,
		cache:     d.Cache,
		top:       d.Top,
		metrics:   d.Metrics,
		loc:       d.Location,
		now:       d.Now,
		log:       d.Log,
	}
}

func (s *Service) Movies(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Movie], error) {
	return s.movies.List(ctx, trimQuery(q))
}

func (s *Service) Movie(ctx context.Context, id int32) (domain.Movie, error) {
	return s.movies.ByID(ctx, id)
}

func (s *Service) CreateMovie(ctx context.Context, in domain.MovieInput) (domain.Movie, error) {
	return s.movies.Create(ctx, trimMovie(in))
}

// UpdateMovie сбрасывает карточки сеансов фильма: в них название и длительность
func (s *Service) UpdateMovie(ctx context.Context, id int32, in domain.MovieInput) (domain.Movie, error) {
	m, err := s.movies.Update(ctx, id, trimMovie(in))
	if err != nil {
		return domain.Movie{}, err
	}
	s.dropCardsOf(ctx, s.sessions.IDsByMovie, id)
	return m, nil
}

func (s *Service) DeleteMovie(ctx context.Context, id int32) error {
	return s.movies.Delete(ctx, id)
}

func (s *Service) Genres(ctx context.Context) ([]domain.Genre, error) {
	return s.genres.List(ctx)
}

func (s *Service) Genre(ctx context.Context, id int32) (domain.Genre, error) {
	return s.genres.ByID(ctx, id)
}

func (s *Service) CreateGenre(ctx context.Context, name string) (domain.Genre, error) {
	return s.genres.Create(ctx, strings.TrimSpace(name))
}

func (s *Service) UpdateGenre(ctx context.Context, id int32, name string) (domain.Genre, error) {
	return s.genres.Update(ctx, id, strings.TrimSpace(name))
}

func (s *Service) DeleteGenre(ctx context.Context, id int32) error {
	return s.genres.Delete(ctx, id)
}

func (s *Service) Halls(ctx context.Context) ([]domain.Hall, error) {
	return s.halls.List(ctx)
}

func (s *Service) Hall(ctx context.Context, id int32) (domain.Hall, error) {
	return s.halls.ByID(ctx, id)
}

func (s *Service) CreateHall(ctx context.Context, in domain.HallInput, rows []domain.SeatRow) (domain.Hall, error) {
	in.Name = strings.TrimSpace(in.Name)
	return s.halls.Create(ctx, in, rows)
}

// UpdateHall сбрасывает карточки сеансов зала: в них название и тип зала
func (s *Service) UpdateHall(ctx context.Context, id int32, in domain.HallInput) (domain.Hall, error) {
	in.Name = strings.TrimSpace(in.Name)
	h, err := s.halls.Update(ctx, id, in)
	if err != nil {
		return domain.Hall{}, err
	}
	s.dropCardsOf(ctx, s.sessions.IDsByHall, id)
	return h, nil
}

func (s *Service) DeleteHall(ctx context.Context, id int32) error {
	return s.halls.Delete(ctx, id)
}

func (s *Service) Customers(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Customer], error) {
	return s.customers.List(ctx, trimQuery(q))
}

func (s *Service) Customer(ctx context.Context, id int32) (domain.Customer, error) {
	return s.customers.ByID(ctx, id)
}

func (s *Service) UpdateCustomer(ctx context.Context, actor domain.Principal, id int32,
	in domain.CustomerUpdate,
) (domain.Customer, error) {
	target, err := s.customers.ByID(ctx, id)
	if err != nil {
		return domain.Customer{}, err
	}
	if (target.Role == domain.RoleRoot) != (in.Role == domain.RoleRoot) {
		return domain.Customer{}, domain.ErrRootProtected
	}
	if actor.Role != domain.RoleRoot && (in.Role != target.Role || !canManage(actor, target)) {
		return domain.Customer{}, domain.ErrRootOnly
	}
	in.FullName = strings.TrimSpace(in.FullName)
	in.Email = domain.NormalizeEmail(in.Email)
	in.Phone = strings.TrimSpace(in.Phone)
	return s.customers.Update(ctx, id, in)
}

func (s *Service) DeleteCustomer(ctx context.Context, actor domain.Principal, id int32) error {
	if actor.CustomerID == id {
		return domain.ErrSelfAction
	}
	target, err := s.customers.ByID(ctx, id)
	if err != nil {
		return err
	}
	if target.Role == domain.RoleRoot {
		return domain.ErrRootProtected
	}
	if actor.Role != domain.RoleRoot && !canManage(actor, target) {
		return domain.ErrRootOnly
	}
	return s.customers.Delete(ctx, id)
}

// canManage — обычный администратор правит клиентов и себя, но не других администраторов
func canManage(actor domain.Principal, target domain.Customer) bool {
	return target.Role == domain.RoleCustomer || target.ID == actor.CustomerID
}

func trimQuery(q domain.ListQuery) domain.ListQuery {
	q.Search = strings.TrimSpace(q.Search)
	return q
}

func trimMovie(in domain.MovieInput) domain.MovieInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.PosterURL = strings.TrimSpace(in.PosterURL)
	return in
}
