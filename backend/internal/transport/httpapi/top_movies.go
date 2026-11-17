package httpapi

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const defaultTopLimit = 10

type topMoviesRequest struct {
	Limit int `query:"limit" json:"limit" validate:"min=1,max=20"`
}

type topMovieResponse struct {
	Movie   movieResponse `json:"movie"`
	Tickets int64         `json:"tickets"`
}

func (h *catalogHandler) topMovies(c *echo.Context) error {
	req := topMoviesRequest{Limit: defaultTopLimit}
	if err := echo.BindQueryParams(c, &req); err != nil {
		return err
	}
	if err := c.Validate(&req); err != nil {
		return err
	}
	top, err := h.catalog.TopMovies(c.Request().Context(), req.Limit)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, itemsResponse[topMovieResponse]{Items: mapSlice(top, func(t domain.TopMovie) topMovieResponse {
		return topMovieResponse{Movie: toMovieResponse(t.Movie), Tickets: t.Tickets}
	})})
}
