package httpapi

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

// столбец sessions.base_price — NUMERIC(8,2)
var maxBasePrice = decimal.RequireFromString("999999.99")

type SessionService interface {
	Sessions(ctx context.Context, q domain.SessionQuery) ([]domain.Session, error)
	Session(ctx context.Context, id int32) (domain.Session, error)
	CreateSession(ctx context.Context, in domain.SessionInput) (domain.Session, error)
	UpdateSession(ctx context.Context, id int32, in domain.SessionInput) (domain.Session, error)
	DeleteSession(ctx context.Context, id int32) error
}

type sessionHandler struct {
	sessions SessionService
}

func (h *sessionHandler) routes(g *echo.Group, admin ...echo.MiddlewareFunc) {
	g.GET("/sessions", h.list)
	g.GET("/sessions/:id", h.get)
	g.POST("/sessions", h.create, admin...)
	g.PUT("/sessions/:id", h.update, admin...)
	g.DELETE("/sessions/:id", h.delete, admin...)
}

type afishaRequest struct {
	Date    string `query:"date"     json:"date"     validate:"omitempty,datetime=2006-01-02"`
	MovieID int32  `query:"movie_id" json:"movie_id" validate:"omitempty,min=1"`
}

type sessionRequest struct {
	MovieID   int32           `json:"movie_id"   validate:"required,min=1"`
	HallID    int32           `json:"hall_id"    validate:"required,min=1"`
	StartsAt  time.Time       `json:"starts_at"  validate:"required,gt"`
	BasePrice decimal.Decimal `json:"base_price" validate:"-"`
}

type sessionMovieResponse struct {
	ID          int32  `json:"id"`
	Title       string `json:"title"`
	DurationMin int32  `json:"duration_min"`
	AgeRating   string `json:"age_rating"`
}

type sessionHallResponse struct {
	ID   int32  `json:"id"`
	Name string `json:"name"`
	Type string `json:"hall_type"`
}

type sessionResponse struct {
	ID        int32                `json:"id"`
	StartsAt  time.Time            `json:"starts_at"`
	EndsAt    time.Time            `json:"ends_at"`
	BasePrice string               `json:"base_price"`
	FreeSeats *int32               `json:"free_seats,omitempty"`
	Movie     sessionMovieResponse `json:"movie"`
	Hall      sessionHallResponse  `json:"hall"`
}

func toSessionResponse(s domain.Session) sessionResponse {
	return sessionResponse{
		ID:        s.ID,
		StartsAt:  s.StartsAt,
		EndsAt:    s.EndsAt(),
		BasePrice: s.BasePrice.StringFixed(2),
		Movie: sessionMovieResponse{
			ID:          s.Movie.ID,
			Title:       s.Movie.Title,
			DurationMin: s.Movie.DurationMin,
			AgeRating:   s.Movie.AgeRating,
		},
		Hall: sessionHallResponse{ID: s.Hall.ID, Name: s.Hall.Name, Type: string(s.Hall.Type)},
	}
}

// в афише есть число свободных мест, в карточке его нет: карточка кэшируется на час
func toAfishaItem(s domain.Session) sessionResponse {
	r := toSessionResponse(s)
	r.FreeSeats = &s.FreeSeats
	return r
}

func (h *sessionHandler) list(c *echo.Context) error {
	var req afishaRequest
	if err := echo.BindQueryParams(c, &req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}
	var day time.Time
	if req.Date != "" {
		var err error
		if day, err = time.Parse(time.DateOnly, req.Date); err != nil {
			return &validationError{fields: map[string]string{"date": "Дата в формате ГГГГ-ММ-ДД"}}
		}
	}
	sessions, err := h.sessions.Sessions(c.Request().Context(), domain.SessionQuery{Day: day, MovieID: req.MovieID})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, itemsResponse[sessionResponse]{Items: mapSlice(sessions, toAfishaItem)})
}

func (h *sessionHandler) get(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	s, err := h.sessions.Session(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toSessionResponse(s))
}

func (h *sessionHandler) create(c *echo.Context) error {
	in, err := bindSession(c)
	if err != nil {
		return err
	}
	s, err := h.sessions.CreateSession(c.Request().Context(), in)
	if err != nil {
		return err
	}
	return created(c, "sessions", s.ID, toSessionResponse(s))
}

func (h *sessionHandler) update(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	in, err := bindSession(c)
	if err != nil {
		return err
	}
	s, err := h.sessions.UpdateSession(c.Request().Context(), id, in)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toSessionResponse(s))
}

func (h *sessionHandler) delete(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.sessions.DeleteSession(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// bindSession проверяет цену вручную: валидатор не умеет работать с decimal
func bindSession(c *echo.Context) (domain.SessionInput, error) {
	var req sessionRequest
	if err := echo.BindBody(c, &req); err != nil {
		return domain.SessionInput{}, err
	}
	fields := map[string]string{}
	if err := c.Validate(&req); err != nil {
		ve, ok := errors.AsType[*validationError](err)
		if !ok {
			return domain.SessionInput{}, err
		}
		maps.Copy(fields, ve.fields)
	}
	if msg := priceProblem(req.BasePrice); msg != "" {
		fields["base_price"] = msg
	}
	if len(fields) > 0 {
		return domain.SessionInput{}, &validationError{fields: fields}
	}
	return domain.SessionInput{
		MovieID:   req.MovieID,
		HallID:    req.HallID,
		StartsAt:  req.StartsAt,
		BasePrice: req.BasePrice,
	}, nil
}

func priceProblem(p decimal.Decimal) string {
	switch {
	case !p.IsPositive():
		return "Больше нуля"
	case !p.Equal(p.Round(2)):
		return "Не больше двух знаков после запятой"
	case p.GreaterThan(maxBasePrice):
		return "Не больше " + maxBasePrice.String()
	default:
		return ""
	}
}
