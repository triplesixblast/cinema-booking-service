package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type OrderService interface {
	Checkout(ctx context.Context, in domain.CheckoutInput) (domain.Order, error)
}

type orderHandler struct {
	orders OrderService
}

func (h *orderHandler) routes(g *echo.Group, customer echo.MiddlewareFunc) {
	g.POST("/orders/checkout", h.checkout, customer)
}

type checkoutRequest struct {
	SessionID int32   `json:"session_id" validate:"required,min=1"`
	SeatIDs   []int32 `json:"seat_ids"   validate:"required,min=1,max=10,unique,dive,min=1"`
}

type ticketResponse struct {
	ID        int32  `json:"id"`
	SessionID int32  `json:"session_id"`
	SeatID    int32  `json:"seat_id"`
	Row       int32  `json:"row"`
	Number    int32  `json:"number"`
	SeatType  string `json:"seat_type"`
	Price     string `json:"price"`
	Status    string `json:"status"`
}

type orderResponse struct {
	ID        int32            `json:"id"`
	Status    string           `json:"status"`
	CreatedAt time.Time        `json:"created_at"`
	Total     string           `json:"total"`
	Tickets   []ticketResponse `json:"tickets"`
}

func toOrderResponse(o domain.Order) orderResponse {
	return orderResponse{
		ID:        o.ID,
		Status:    string(o.Status),
		CreatedAt: o.CreatedAt.Truncate(time.Second),
		Total:     o.Total.StringFixed(2),
		Tickets: mapSlice(o.Tickets, func(t domain.Ticket) ticketResponse {
			return ticketResponse{
				ID:        t.ID,
				SessionID: t.SessionID,
				SeatID:    t.SeatID,
				Row:       t.Row,
				Number:    t.Number,
				SeatType:  string(t.SeatType),
				Price:     t.Price.StringFixed(2),
				Status:    string(t.Status),
			}
		}),
	}
}

func (h *orderHandler) checkout(c *echo.Context) error {
	p, ok := principalFrom(c)
	if !ok {
		return domain.ErrUnauthenticated
	}
	key := c.Request().Header.Get(headerIdempotencyKey)
	if !validHeaderToken(key) {
		return &validationError{fields: map[string]string{
			headerIdempotencyKey: "Обязательный заголовок: до 64 символов, латинские буквы, цифры, «-», «_», «.»",
		}}
	}
	var req checkoutRequest
	if err := bindAndValidate(c, &req); err != nil {
		return err
	}
	order, err := h.orders.Checkout(c.Request().Context(), domain.CheckoutInput{
		CustomerID:     p.CustomerID,
		IdempotencyKey: key,
		SessionID:      req.SessionID,
		SeatIDs:        req.SeatIDs,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, toOrderResponse(order))
}
