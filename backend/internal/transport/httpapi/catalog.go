package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const defaultPageLimit = 20

type CatalogService interface {
	Movies(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Movie], error)
	Movie(ctx context.Context, id int32) (domain.Movie, error)
	CreateMovie(ctx context.Context, in domain.MovieInput) (domain.Movie, error)
	UpdateMovie(ctx context.Context, id int32, in domain.MovieInput) (domain.Movie, error)
	DeleteMovie(ctx context.Context, id int32) error
	TopMovies(ctx context.Context, limit int) ([]domain.TopMovie, error)

	Genres(ctx context.Context) ([]domain.Genre, error)
	Genre(ctx context.Context, id int32) (domain.Genre, error)
	CreateGenre(ctx context.Context, name string) (domain.Genre, error)
	UpdateGenre(ctx context.Context, id int32, name string) (domain.Genre, error)
	DeleteGenre(ctx context.Context, id int32) error

	Halls(ctx context.Context) ([]domain.Hall, error)
	Hall(ctx context.Context, id int32) (domain.Hall, error)
	CreateHall(ctx context.Context, in domain.HallInput, rows []domain.SeatRow) (domain.Hall, error)
	UpdateHall(ctx context.Context, id int32, in domain.HallInput) (domain.Hall, error)
	DeleteHall(ctx context.Context, id int32) error

	Customers(ctx context.Context, q domain.ListQuery) (domain.Page[domain.Customer], error)
	Customer(ctx context.Context, id int32) (domain.Customer, error)
	UpdateCustomer(ctx context.Context, actor domain.Principal, id int32, in domain.CustomerUpdate) (domain.Customer, error)
	DeleteCustomer(ctx context.Context, actor domain.Principal, id int32) error
}

type catalogHandler struct {
	catalog CatalogService
}

// routes: читать фильмы, жанры и залы может любой, менять — только администратор
func (h *catalogHandler) routes(g *echo.Group, admin ...echo.MiddlewareFunc) {
	g.GET("/movies", h.listMovies)
	g.GET("/movies/:id", h.movie)
	g.POST("/movies", h.createMovie, admin...)
	g.PUT("/movies/:id", h.updateMovie, admin...)
	g.DELETE("/movies/:id", h.deleteMovie, admin...)
	g.GET("/top-movies", h.topMovies)

	g.GET("/genres", h.genres)
	g.GET("/genres/:id", h.genre)
	g.POST("/genres", h.createGenre, admin...)
	g.PUT("/genres/:id", h.updateGenre, admin...)
	g.DELETE("/genres/:id", h.deleteGenre, admin...)

	g.GET("/halls", h.halls)
	g.GET("/halls/:id", h.hall)
	g.POST("/halls", h.createHall, admin...)
	g.PUT("/halls/:id", h.updateHall, admin...)
	g.DELETE("/halls/:id", h.deleteHall, admin...)

	g.GET("/customers", h.listCustomers, admin...)
	g.GET("/customers/:id", h.customer, admin...)
	g.PUT("/customers/:id", withPrincipal(h.updateCustomer), admin...)
	g.DELETE("/customers/:id", withPrincipal(h.deleteCustomer), admin...)
}

type listRequest struct {
	Search string `query:"q"      json:"q"      validate:"max=100"`
	Limit  int32  `query:"limit"  json:"limit"  validate:"min=1,max=100"`
	Offset int32  `query:"offset" json:"offset" validate:"min=0"`
}

type pageResponse[T any] struct {
	Items  []T   `json:"items"`
	Total  int64 `json:"total"`
	Limit  int32 `json:"limit"`
	Offset int32 `json:"offset"`
}

type itemsResponse[T any] struct {
	Items []T `json:"items"`
}

func bindList(c *echo.Context) (domain.ListQuery, error) {
	req := listRequest{Limit: defaultPageLimit}
	if err := bindQuery(c, &req); err != nil {
		return domain.ListQuery{}, err
	}
	return domain.ListQuery{Search: req.Search, Limit: req.Limit, Offset: req.Offset}, nil
}

func toPage[T, R any](p domain.Page[T], q domain.ListQuery, convert func(T) R) pageResponse[R] {
	return pageResponse[R]{Items: mapSlice(p.Items, convert), Total: p.Total, Limit: q.Limit, Offset: q.Offset}
}

func mapSlice[T, R any](in []T, convert func(T) R) []R {
	out := make([]R, len(in))
	for i, v := range in {
		out[i] = convert(v)
	}
	return out
}

// pathID разбирает :id из пути. id, которого не может быть в базе, — это 404
func pathID(c *echo.Context) (int32, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 32)
	if err != nil || id <= 0 {
		return 0, domain.ErrNotFound
	}
	return int32(id), nil
}

func created(c *echo.Context, resource string, id int32, body any) error {
	c.Response().Header().Set(echo.HeaderLocation, fmt.Sprintf("%s/%s/%d", apiPrefix, resource, id))
	return c.JSON(http.StatusCreated, body)
}

type genreRequest struct {
	Name string `json:"name" validate:"notblank,max=50"`
}

type genreResponse struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
}

func toGenreResponse(g domain.Genre) genreResponse {
	return genreResponse{ID: g.ID, Name: g.Name}
}

type movieRequest struct {
	Title       string  `json:"title"        validate:"notblank,max=200"`
	DurationMin int32   `json:"duration_min" validate:"required,min=1,max=400"`
	AgeRating   string  `json:"age_rating"   validate:"required,oneof=0+ 6+ 12+ 16+ 18+"`
	ReleaseYear int32   `json:"release_year" validate:"omitempty,min=1895,max=2100"`
	Description string  `json:"description"  validate:"max=5000"`
	PosterURL   string  `json:"poster_url"   validate:"omitempty,max=2048,http_url"`
	GenreIDs    []int32 `json:"genre_ids"    validate:"max=10,unique,dive,min=1"`
}

func (r movieRequest) input() domain.MovieInput {
	return domain.MovieInput{
		Title:       r.Title,
		DurationMin: r.DurationMin,
		AgeRating:   r.AgeRating,
		ReleaseYear: r.ReleaseYear,
		Description: r.Description,
		PosterURL:   r.PosterURL,
		GenreIDs:    r.GenreIDs,
	}
}

type movieResponse struct {
	ID          int32           `json:"id"`
	Title       string          `json:"title"`
	DurationMin int32           `json:"duration_min"`
	AgeRating   string          `json:"age_rating"`
	ReleaseYear int32           `json:"release_year,omitempty"`
	Description string          `json:"description,omitempty"`
	PosterURL   string          `json:"poster_url,omitempty"`
	Genres      []genreResponse `json:"genres"`
}

func toMovieResponse(m domain.Movie) movieResponse {
	return movieResponse{
		ID:          m.ID,
		Title:       m.Title,
		DurationMin: m.DurationMin,
		AgeRating:   m.AgeRating,
		ReleaseYear: m.ReleaseYear,
		Description: m.Description,
		PosterURL:   m.PosterURL,
		Genres:      mapSlice(m.Genres, toGenreResponse),
	}
}

type hallRequest struct {
	Name string `json:"name"      validate:"notblank,max=50"`
	Type string `json:"hall_type" validate:"required,oneof=2D 3D IMAX"`
}

type seatRowRequest struct {
	Seats    int32  `json:"seats"     validate:"required,min=1,max=100"`
	SeatType string `json:"seat_type" validate:"required,oneof=standard vip sofa"`
}

// места задаются только при создании зала: на них ссылаются проданные билеты
type hallCreateRequest struct {
	Name string           `json:"name"      validate:"notblank,max=50"`
	Type string           `json:"hall_type" validate:"required,oneof=2D 3D IMAX"`
	Rows []seatRowRequest `json:"rows"      validate:"required,min=1,max=50,dive"`
}

type hallResponse struct {
	ID        int32  `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"hall_type"`
	SeatCount int32  `json:"seat_count"`
}

func toHallResponse(h domain.Hall) hallResponse {
	return hallResponse{ID: h.ID, Name: h.Name, Type: string(h.Type), SeatCount: h.SeatCount}
}

func (h *catalogHandler) listMovies(c *echo.Context) error {
	q, err := bindList(c)
	if err != nil {
		return err
	}
	page, err := h.catalog.Movies(c.Request().Context(), q)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toPage(page, q, toMovieResponse))
}

func (h *catalogHandler) movie(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	m, err := h.catalog.Movie(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toMovieResponse(m))
}

func (h *catalogHandler) createMovie(c *echo.Context) error {
	var req movieRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	m, err := h.catalog.CreateMovie(c.Request().Context(), req.input())
	if err != nil {
		return err
	}
	return created(c, "movies", m.ID, toMovieResponse(m))
}

func (h *catalogHandler) updateMovie(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var req movieRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	m, err := h.catalog.UpdateMovie(c.Request().Context(), id, req.input())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toMovieResponse(m))
}

func (h *catalogHandler) deleteMovie(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.catalog.DeleteMovie(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *catalogHandler) genres(c *echo.Context) error {
	genres, err := h.catalog.Genres(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, itemsResponse[genreResponse]{Items: mapSlice(genres, toGenreResponse)})
}

func (h *catalogHandler) genre(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	g, err := h.catalog.Genre(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toGenreResponse(g))
}

func (h *catalogHandler) createGenre(c *echo.Context) error {
	var req genreRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	g, err := h.catalog.CreateGenre(c.Request().Context(), req.Name)
	if err != nil {
		return err
	}
	return created(c, "genres", g.ID, toGenreResponse(g))
}

func (h *catalogHandler) updateGenre(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var req genreRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	g, err := h.catalog.UpdateGenre(c.Request().Context(), id, req.Name)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toGenreResponse(g))
}

func (h *catalogHandler) deleteGenre(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.catalog.DeleteGenre(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *catalogHandler) halls(c *echo.Context) error {
	halls, err := h.catalog.Halls(c.Request().Context())
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, itemsResponse[hallResponse]{Items: mapSlice(halls, toHallResponse)})
}

func (h *catalogHandler) hall(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	hall, err := h.catalog.Hall(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toHallResponse(hall))
}

func (h *catalogHandler) createHall(c *echo.Context) error {
	var req hallCreateRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	rows := mapSlice(req.Rows, func(r seatRowRequest) domain.SeatRow {
		return domain.SeatRow{Seats: r.Seats, Type: domain.SeatType(r.SeatType)}
	})
	hall, err := h.catalog.CreateHall(c.Request().Context(), domain.HallInput{Name: req.Name, Type: domain.HallType(req.Type)}, rows)
	if err != nil {
		return err
	}
	return created(c, "halls", hall.ID, toHallResponse(hall))
}

func (h *catalogHandler) updateHall(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var req hallRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	hall, err := h.catalog.UpdateHall(c.Request().Context(), id, domain.HallInput{Name: req.Name, Type: domain.HallType(req.Type)})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toHallResponse(hall))
}

func (h *catalogHandler) deleteHall(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.catalog.DeleteHall(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
