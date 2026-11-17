package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type ReportService interface {
	CustomerTickets(ctx context.Context, email string) (domain.Report[[]domain.CustomerTicket], error)
	MoviesAboveAverage(ctx context.Context) (domain.Report[[]domain.MovieRevenue], error)
	CustomersWithoutOrders(ctx context.Context) (domain.Report[[]domain.CustomerContact], error)
	RevenueByHall(ctx context.Context) (domain.Report[[]domain.HallRevenue], error)
	SeatTypeSales(ctx context.Context) (domain.Report[[]domain.SeatTypeSales], error)
	TopCustomers(ctx context.Context) (domain.Report[[]domain.TopCustomer], error)
	SessionOccupancy(ctx context.Context, sessionID int32) (domain.Report[domain.SessionOccupancy], error)
	PriceLog(ctx context.Context) (domain.Report[[]domain.PriceChange], error)
}

type reportHandler struct {
	reports ReportService
}

func (h *reportHandler) routes(g *echo.Group, admin ...echo.MiddlewareFunc) {
	g.GET("/reports/customer-tickets", h.customerTickets, admin...)
	g.GET("/reports/movies-above-average", listReport(h, ReportService.MoviesAboveAverage, toMovieRevenueResponse), admin...)
	g.GET("/reports/customers-without-orders", listReport(h, ReportService.CustomersWithoutOrders, toCustomerContactResponse), admin...)
	g.GET("/reports/revenue-by-hall", listReport(h, ReportService.RevenueByHall, toHallRevenueResponse), admin...)
	g.GET("/reports/seat-types", listReport(h, ReportService.SeatTypeSales, toSeatTypeSalesResponse), admin...)
	g.GET("/reports/top-customers", listReport(h, ReportService.TopCustomers, toTopCustomerResponse), admin...)
	g.GET("/reports/occupancy/:id", h.occupancy, admin...)
	g.GET("/reports/price-log", listReport(h, ReportService.PriceLog, toPriceChangeResponse), admin...)
}

type reportResponse[T any] struct {
	Data T      `json:"data"`
	SQL  string `json:"sql"`
}

func writeReport[T, R any](c *echo.Context, rep domain.Report[[]T], convert func(T) R) error {
	return c.JSON(http.StatusOK, reportResponse[[]R]{Data: mapSlice(rep.Data, convert), SQL: rep.SQL})
}

// listReport — обработчик отчёта без параметров
func listReport[T, R any](h *reportHandler, fetch func(ReportService, context.Context) (domain.Report[[]T], error),
	convert func(T) R,
) echo.HandlerFunc {
	return func(c *echo.Context) error {
		rep, err := fetch(h.reports, c.Request().Context())
		if err != nil {
			return err
		}
		return writeReport(c, rep, convert)
	}
}

type customerTicketsRequest struct {
	Email string `query:"email" json:"email" validate:"required,email,max=150"`
}

func (h *reportHandler) customerTickets(c *echo.Context) error {
	var req customerTicketsRequest
	if err := echo.BindQueryParams(c, &req); err != nil {
		return err
	}
	req.Email = domain.NormalizeEmail(req.Email)
	if err := c.Validate(&req); err != nil {
		return err
	}
	rep, err := h.reports.CustomerTickets(c.Request().Context(), req.Email)
	if err != nil {
		return err
	}
	return writeReport(c, rep, toCustomerTicketResponse)
}

func (h *reportHandler) occupancy(c *echo.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	rep, err := h.reports.SessionOccupancy(c.Request().Context(), id)
	if err != nil {
		return err
	}
	o := rep.Data
	return c.JSON(http.StatusOK, reportResponse[occupancyResponse]{
		Data: occupancyResponse{
			SessionID: o.SessionID,
			Title:     o.Title,
			Hall:      o.Hall,
			StartsAt:  o.StartsAt,
			Occupancy: o.Occupancy.StringFixed(1),
			FreeSeats: o.FreeSeats,
		},
		SQL: rep.SQL,
	})
}

type customerTicketResponse struct {
	FullName  string `json:"full_name"`
	OrderID   int32  `json:"order_id"`
	TicketID  int32  `json:"ticket_id"`
	SessionID int32  `json:"session_id"`
	SeatID    int32  `json:"seat_id"`
	Price     string `json:"price"`
}

func toCustomerTicketResponse(t domain.CustomerTicket) customerTicketResponse {
	return customerTicketResponse{
		FullName:  t.FullName,
		OrderID:   t.OrderID,
		TicketID:  t.TicketID,
		SessionID: t.SessionID,
		SeatID:    t.SeatID,
		Price:     t.Price.StringFixed(2),
	}
}

type movieRevenueResponse struct {
	ID          int32  `json:"id"`
	Title       string `json:"title"`
	TicketsSold int64  `json:"tickets_sold"`
	Revenue     string `json:"revenue"`
}

func toMovieRevenueResponse(m domain.MovieRevenue) movieRevenueResponse {
	return movieRevenueResponse{ID: m.ID, Title: m.Title, TicketsSold: m.TicketsSold, Revenue: m.Revenue.StringFixed(2)}
}

type customerContactResponse struct {
	ID       int32  `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
}

func toCustomerContactResponse(c domain.CustomerContact) customerContactResponse {
	return customerContactResponse{ID: c.ID, FullName: c.FullName, Email: c.Email}
}

type hallRevenueResponse struct {
	ID       int32  `json:"id"`
	Name     string `json:"name"`
	Tickets  int64  `json:"tickets"`
	Revenue  string `json:"revenue"`
	AvgPrice string `json:"avg_price"`
}

func toHallRevenueResponse(h domain.HallRevenue) hallRevenueResponse {
	return hallRevenueResponse{
		ID:       h.ID,
		Name:     h.Name,
		Tickets:  h.Tickets,
		Revenue:  h.Revenue.StringFixed(2),
		AvgPrice: h.AvgPrice.StringFixed(2),
	}
}

type seatTypeSalesResponse struct {
	SeatType string `json:"seat_type"`
	Sold     int64  `json:"sold"`
	Revenue  string `json:"revenue"`
}

func toSeatTypeSalesResponse(s domain.SeatTypeSales) seatTypeSalesResponse {
	return seatTypeSalesResponse{SeatType: string(s.SeatType), Sold: s.Sold, Revenue: s.Revenue.StringFixed(2)}
}

type topCustomerResponse struct {
	Place    int64  `json:"place"`
	ID       int32  `json:"id"`
	FullName string `json:"full_name"`
	Email    string `json:"email"`
	Spent    string `json:"spent"`
}

func toTopCustomerResponse(c domain.TopCustomer) topCustomerResponse {
	return topCustomerResponse{Place: c.Place, ID: c.ID, FullName: c.FullName, Email: c.Email, Spent: c.Spent.StringFixed(2)}
}

type occupancyResponse struct {
	SessionID int32     `json:"session_id"`
	Title     string    `json:"title"`
	Hall      string    `json:"hall"`
	StartsAt  time.Time `json:"starts_at"`
	Occupancy string    `json:"occupancy"`
	FreeSeats int64     `json:"free_seats"`
}

type priceChangeResponse struct {
	ID        int32     `json:"id"`
	SessionID int32     `json:"session_id"`
	Title     string    `json:"title"`
	StartsAt  time.Time `json:"starts_at"`
	OldPrice  string    `json:"old_price"`
	NewPrice  string    `json:"new_price"`
	ChangedAt time.Time `json:"changed_at"`
}

func toPriceChangeResponse(p domain.PriceChange) priceChangeResponse {
	return priceChangeResponse{
		ID:        p.ID,
		SessionID: p.SessionID,
		Title:     p.Title,
		StartsAt:  p.StartsAt,
		OldPrice:  p.OldPrice.StringFixed(2),
		NewPrice:  p.NewPrice.StringFixed(2),
		ChangedAt: p.ChangedAt.Truncate(time.Second),
	}
}
