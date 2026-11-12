package catalog

import (
	"context"
	"strings"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type MovieRepository interface {
	List(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Movie], error)
	ByID(ctx context.Context, id int32) (domain.Movie, error)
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

type Service struct {
	movies    MovieRepository
	genres    GenreRepository
	halls     HallRepository
	customers CustomerRepository
}

func NewService(movies MovieRepository, genres GenreRepository, halls HallRepository,
	customers CustomerRepository,
) *Service {
	return &Service{movies: movies, genres: genres, halls: halls, customers: customers}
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

func (s *Service) UpdateMovie(ctx context.Context, id int32, in domain.MovieInput) (domain.Movie, error) {
	return s.movies.Update(ctx, id, trimMovie(in))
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

func (s *Service) UpdateHall(ctx context.Context, id int32, in domain.HallInput) (domain.Hall, error) {
	in.Name = strings.TrimSpace(in.Name)
	return s.halls.Update(ctx, id, in)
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

// UpdateCustomer не даёт администратору снять роль с самого себя,
// иначе можно остаться без единого администратора
func (s *Service) UpdateCustomer(ctx context.Context, actor domain.Principal, id int32,
	in domain.CustomerUpdate,
) (domain.Customer, error) {
	if actor.CustomerID == id && in.Role != domain.RoleAdmin {
		return domain.Customer{}, domain.ErrSelfAction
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
	return s.customers.Delete(ctx, id)
}

func trimQuery(q domain.ListQuery) domain.ListQuery {
	q.Search = strings.TrimSpace(q.Search)
	return q
}

func trimMovie(in domain.MovieInput) domain.MovieInput {
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	return in
}
