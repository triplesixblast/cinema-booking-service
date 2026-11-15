package httpapi

import (
	"context"
	"math"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type BookingService interface {
	SeatMap(ctx context.Context, sessionID, customerID int32) ([]domain.SeatState, error)
	Lock(ctx context.Context, customerID, sessionID int32, seatIDs []int32) (domain.Cart, error)
	Unlock(ctx context.Context, customerID, sessionID int32) error
	Cart(ctx context.Context, customerID int32) (domain.Cart, bool, error)
}

type bookingHandler struct {
	booking BookingService
}

func (h *bookingHandler) routes(g *echo.Group, guest, customer echo.MiddlewareFunc) {
	g.GET("/sessions/:id/seats", h.seats, guest)
	g.POST("/sessions/:id/lock", h.lock, customer)
	g.DELETE("/sessions/:id/lock", h.unlock, customer)
	g.GET("/checkout", h.checkout, customer)
}

type lockRequest struct {
	SeatIDs []int32 `json:"seat_ids" validate:"required,min=1,max=10,unique,dive,min=1"`
}

type seatResponse struct {
	ID       int32  `json:"id"`
	Row      int32  `json:"row"`
	Number   int32  `json:"number"`
	SeatType string `json:"seat_type"`
	Price    string `json:"price"`
	Status   string `json:"status"`
}

type seatMapResponse struct {
	SessionID int32          `json:"session_id"`
	Seats     []seatResponse `json:"seats"`
}

type cartSeatResponse struct {
	SeatID int32  `json:"seat_id"`
	Price  string `json:"price"`
}

type cartResponse struct {
	SessionID int32              `json:"session_id"`
	Seats     []cartSeatResponse `json:"seats"`
	Total     string             `json:"total"`
	ExpiresAt time.Time          `json:"expires_at"`
	ExpiresIn int                `json:"expires_in"`
}

func toSeatResponse(s domain.SeatState) seatResponse {
	return seatResponse{
		ID:       s.ID,
		Row:      s.Row,
		Number:   s.Number,
		SeatType: string(s.Type),
		Price:    s.Price.StringFixed(2),
		Status:   string(s.Status),
	}
}

// expires_in нужен таймеру на странице: часы клиента могут спешить
func toCartResponse(c domain.Cart) cartResponse {
	return cartResponse{
		SessionID: c.SessionID,
		Seats: mapSlice(c.Seats, func(s domain.CartSeat) cartSeatResponse {
			return cartSeatResponse{SeatID: s.SeatID, Price: s.Price.StringFixed(2)}
		}),
		Total:     c.Total().StringFixed(2),
		ExpiresAt: c.ExpiresAt.Truncate(time.Second),
		ExpiresIn: max(0, int(math.Round(time.Until(c.ExpiresAt).Seconds()))),
	}
}

func (h *bookingHandler) seats(c *echo.Context) error {
	sessionID, err := pathID(c)
	if err != nil {
		return err
	}
	p, _ := principalFrom(c)
	states, err := h.booking.SeatMap(c.Request().Context(), sessionID, p.CustomerID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, seatMapResponse{SessionID: sessionID, Seats: mapSlice(states, toSeatResponse)})
}

func (h *bookingHandler) lock(c *echo.Context) error {
	p, ok := principalFrom(c)
	if !ok {
		return domain.ErrUnauthenticated
	}
	sessionID, err := pathID(c)
	if err != nil {
		return err
	}
	var req lockRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	cart, err := h.booking.Lock(c.Request().Context(), p.CustomerID, sessionID, req.SeatIDs)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, toCartResponse(cart))
}

func (h *bookingHandler) unlock(c *echo.Context) error {
	p, ok := principalFrom(c)
	if !ok {
		return domain.ErrUnauthenticated
	}
	sessionID, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.booking.Unlock(c.Request().Context(), p.CustomerID, sessionID); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *bookingHandler) checkout(c *echo.Context) error {
	p, ok := principalFrom(c)
	if !ok {
		return domain.ErrUnauthenticated
	}
	cart, found, err := h.booking.Cart(c.Request().Context(), p.CustomerID)
	if err != nil {
		return err
	}
	if !found {
		return c.NoContent(http.StatusNoContent)
	}
	return c.JSON(http.StatusOK, toCartResponse(cart))
}
