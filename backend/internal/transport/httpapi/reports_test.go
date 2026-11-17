package httpapi

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
)

const testReportSQL = "SELECT 1;"

type fakeReports struct {
	err error

	called    bool
	email     string
	sessionID int32
}

func report[T any](f *fakeReports, data T) (domain.Report[T], error) {
	f.called = true
	if f.err != nil {
		return domain.Report[T]{}, f.err
	}
	return domain.Report[T]{Data: data, SQL: testReportSQL}, nil
}

func (f *fakeReports) CustomerTickets(_ context.Context, email string) (domain.Report[[]domain.CustomerTicket], error) {
	f.email = email
	return report(f, []domain.CustomerTicket{{
		FullName: "Иванов Иван", OrderID: 5, TicketID: 9, SessionID: 4, SeatID: 3, Price: decimal.RequireFromString("450"),
	}})
}

func (f *fakeReports) MoviesAboveAverage(context.Context) (domain.Report[[]domain.MovieRevenue], error) {
	return report(f, []domain.MovieRevenue{})
}

func (f *fakeReports) CustomersWithoutOrders(context.Context) (domain.Report[[]domain.CustomerContact], error) {
	return report(f, []domain.CustomerContact{})
}

func (f *fakeReports) RevenueByHall(context.Context) (domain.Report[[]domain.HallRevenue], error) {
	return report(f, []domain.HallRevenue{{
		ID: 3, Name: "IMAX", Tickets: 3,
		Revenue: decimal.RequireFromString("1350.5"), AvgPrice: decimal.RequireFromString("450.17"),
	}})
}

func (f *fakeReports) SeatTypeSales(context.Context) (domain.Report[[]domain.SeatTypeSales], error) {
	return report(f, []domain.SeatTypeSales{})
}

func (f *fakeReports) TopCustomers(context.Context) (domain.Report[[]domain.TopCustomer], error) {
	return report(f, []domain.TopCustomer{})
}

func (f *fakeReports) SessionOccupancy(_ context.Context, sessionID int32) (domain.Report[domain.SessionOccupancy], error) {
	f.sessionID = sessionID
	return report(f, domain.SessionOccupancy{
		SessionID: sessionID, Title: "Тихий дом", Hall: "Зал 1",
		StartsAt:  time.Date(2026, 11, 20, 19, 0, 0, 0, msk),
		Occupancy: decimal.RequireFromString("12.5"), FreeSeats: 35,
	})
}

func (f *fakeReports) PriceLog(context.Context) (domain.Report[[]domain.PriceChange], error) {
	return report(f, []domain.PriceChange{})
}

func newReportServer(t *testing.T, fake *fakeReports) *Server {
	t.Helper()
	return NewServer(testConfig(), logging.New(&bytes.Buffer{}, slog.LevelDebug),
		Deps{Auth: tokenAuth{}, Reports: fake})
}

func TestReportsAdminOnly(t *testing.T) {
	for _, target := range []string{
		"/api/v1/reports/customer-tickets?email=ivanov@mail.ru",
		"/api/v1/reports/movies-above-average",
		"/api/v1/reports/customers-without-orders",
		"/api/v1/reports/revenue-by-hall",
		"/api/v1/reports/seat-types",
		"/api/v1/reports/top-customers",
		"/api/v1/reports/occupancy/4",
		"/api/v1/reports/price-log",
	} {
		t.Run(target, func(t *testing.T) {
			fake := &fakeReports{}
			s := newReportServer(t, fake)

			assert.Equal(t, http.StatusUnauthorized, send(t, s, http.MethodGet, target, "", "").Code, "без входа")
			assert.Equal(t, http.StatusForbidden, send(t, s, http.MethodGet, target, "", customerToken).Code, "клиент")
			assert.False(t, fake.called)

			rec := send(t, s, http.MethodGet, target, "", adminToken)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			assert.True(t, fake.called)
			assert.Equal(t, testReportSQL, decodeJSON[struct{ SQL string }](t, rec).SQL)
		})
	}
}

func TestReportBody(t *testing.T) {
	rec := send(t, newReportServer(t, &fakeReports{}), http.MethodGet, "/api/v1/reports/revenue-by-hall", "", adminToken)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{
		"data": [{"id": 3, "name": "IMAX", "tickets": 3, "revenue": "1350.50", "avg_price": "450.17"}],
		"sql": "SELECT 1;"
	}`, rec.Body.String())
}

func TestCustomerTicketsReport(t *testing.T) {
	fake := &fakeReports{}
	rec := send(t, newReportServer(t, fake), http.MethodGet,
		"/api/v1/reports/customer-tickets?email=%20Ivanov@Mail.RU%20", "", adminToken)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "ivanov@mail.ru", fake.email)
	assert.JSONEq(t, `{
		"data": [{"full_name": "Иванов Иван", "order_id": 5, "ticket_id": 9, "session_id": 4, "seat_id": 3, "price": "450.00"}],
		"sql": "SELECT 1;"
	}`, rec.Body.String())

	for query, msg := range map[string]string{
		"":                 "Обязательное поле",
		"?email=%20%20":    "Обязательное поле",
		"?email=not-email": "Некорректный email",
	} {
		t.Run(query, func(t *testing.T) {
			fake := &fakeReports{}
			rec := send(t, newReportServer(t, fake), http.MethodGet, "/api/v1/reports/customer-tickets"+query, "", adminToken)
			assertFields(t, rec, map[string]string{"email": msg})
			assert.False(t, fake.called)
		})
	}
}

func TestOccupancyReport(t *testing.T) {
	fake := &fakeReports{}
	rec := send(t, newReportServer(t, fake), http.MethodGet, "/api/v1/reports/occupancy/4", "", adminToken)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, int32(4), fake.sessionID)
	assert.JSONEq(t, `{
		"data": {"session_id": 4, "title": "Тихий дом", "hall": "Зал 1", "starts_at": "2026-11-20T19:00:00+03:00",
		         "occupancy": "12.5", "free_seats": 35},
		"sql": "SELECT 1;"
	}`, rec.Body.String())

	fake = &fakeReports{}
	rec = send(t, newReportServer(t, fake), http.MethodGet, "/api/v1/reports/occupancy/abc", "", adminToken)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.False(t, fake.called)

	fake = &fakeReports{err: fmt.Errorf("report: %w", domain.ErrNotFound)}
	rec = send(t, newReportServer(t, fake), http.MethodGet, "/api/v1/reports/occupancy/999", "", adminToken)
	assert.Equal(t, http.StatusNotFound, rec.Code)
}
