package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres/sqlcgen"
	"github.com/triplesixblast/cinema-booking-service/backend/queries"
)

type reportQuery struct {
	name, sql string
}

var (
	reportSQL = splitQueries(queries.Reports)

	customerTicketsReport        = newReportQuery("CustomerTickets")
	moviesAboveAverageReport     = newReportQuery("MoviesAboveAverage")
	customersWithoutOrdersReport = newReportQuery("CustomersWithoutOrders")
	revenueByHallReport          = newReportQuery("RevenueByHall")
	seatTypeSalesReport          = newReportQuery("SeatTypeSales")
	topCustomersReport           = newReportQuery("TopCustomers")
	sessionOccupancyReport       = newReportQuery("SessionOccupancy")
	priceLogReport               = newReportQuery("PriceLog")
)

// splitQueries делит файл запросов sqlc на запросы по строкам «-- name: Имя :тип»
func splitQueries(src string) map[string]string {
	out := make(map[string]string)
	var name string
	var body strings.Builder
	flush := func() {
		if name != "" {
			out[name] = strings.TrimSpace(body.String())
		}
		body.Reset()
	}
	for line := range strings.Lines(src) {
		if rest, ok := strings.CutPrefix(line, "-- name:"); ok {
			flush()
			name = ""
			if f := strings.Fields(rest); len(f) > 0 {
				name = f[0]
			}
			continue
		}
		body.WriteString(line)
	}
	flush()
	return out
}

// newReportQuery падает при старте, если запроса нет в reports.sql
func newReportQuery(name string) reportQuery {
	sql, ok := reportSQL[name]
	if !ok {
		panic(fmt.Sprintf("queries/reports.sql: no query %q", name))
	}
	return reportQuery{name: name, sql: sql}
}

func collect[R, T any](q reportQuery, rows []R, err error, convert func(R) T) (domain.Report[[]T], error) {
	if err != nil {
		return domain.Report[[]T]{}, fmt.Errorf("report %s: %w", q.name, mapError(err))
	}
	data := make([]T, len(rows))
	for i, row := range rows {
		data[i] = convert(row)
	}
	return domain.Report[[]T]{Data: data, SQL: q.sql}, nil
}

type Reports struct {
	db *DB
}

func NewReports(db *DB) *Reports {
	return &Reports{db: db}
}

func (r *Reports) CustomerTickets(ctx context.Context, email string) (domain.Report[[]domain.CustomerTicket], error) {
	rows, err := r.db.queries(ctx).CustomerTickets(ctx, email)
	return collect(customerTicketsReport, rows, err, func(row sqlcgen.CustomerTicketsRow) domain.CustomerTicket {
		return domain.CustomerTicket{
			FullName:  row.FullName,
			OrderID:   row.OrderID,
			TicketID:  row.TicketID,
			SessionID: row.SessionID,
			SeatID:    row.SeatID,
			Price:     row.Price.Decimal,
		}
	})
}

// MoviesAboveAverage читает movie_revenue: цифры отстают от продаж до обновления представления
func (r *Reports) MoviesAboveAverage(ctx context.Context) (domain.Report[[]domain.MovieRevenue], error) {
	rows, err := r.db.queries(ctx).MoviesAboveAverage(ctx)
	return collect(moviesAboveAverageReport, rows, err, func(row sqlcgen.MovieRevenue) domain.MovieRevenue {
		return domain.MovieRevenue{ID: row.ID, Title: row.Title, TicketsSold: row.TicketsSold, Revenue: row.Revenue}
	})
}

func (r *Reports) CustomersWithoutOrders(ctx context.Context) (domain.Report[[]domain.CustomerContact], error) {
	rows, err := r.db.queries(ctx).CustomersWithoutOrders(ctx)
	return collect(customersWithoutOrdersReport, rows, err, func(row sqlcgen.CustomersWithoutOrdersRow) domain.CustomerContact {
		return domain.CustomerContact{ID: row.ID, FullName: row.FullName, Email: row.Email}
	})
}

func (r *Reports) RevenueByHall(ctx context.Context) (domain.Report[[]domain.HallRevenue], error) {
	rows, err := r.db.queries(ctx).RevenueByHall(ctx)
	return collect(revenueByHallReport, rows, err, func(row sqlcgen.RevenueByHallRow) domain.HallRevenue {
		return domain.HallRevenue{ID: row.ID, Name: row.Name, Tickets: row.Tickets, Revenue: row.Revenue, AvgPrice: row.AvgPrice}
	})
}

func (r *Reports) SeatTypeSales(ctx context.Context) (domain.Report[[]domain.SeatTypeSales], error) {
	rows, err := r.db.queries(ctx).SeatTypeSales(ctx)
	return collect(seatTypeSalesReport, rows, err, func(row sqlcgen.SeatTypeSalesRow) domain.SeatTypeSales {
		return domain.SeatTypeSales{SeatType: domain.SeatType(row.SeatType), Sold: row.Sold, Revenue: row.Revenue}
	})
}

func (r *Reports) TopCustomers(ctx context.Context) (domain.Report[[]domain.TopCustomer], error) {
	rows, err := r.db.queries(ctx).TopCustomers(ctx)
	return collect(topCustomersReport, rows, err, func(row sqlcgen.TopCustomersRow) domain.TopCustomer {
		return domain.TopCustomer{ID: row.ID, FullName: row.FullName, Email: row.Email, Spent: row.Spent, Place: row.Place}
	})
}

func (r *Reports) SessionOccupancy(ctx context.Context, sessionID int32) (domain.Report[domain.SessionOccupancy], error) {
	row, err := r.db.queries(ctx).SessionOccupancy(ctx, sessionID)
	if err != nil {
		return domain.Report[domain.SessionOccupancy]{}, fmt.Errorf("report %s of session %d: %w", sessionOccupancyReport.name, sessionID, mapError(err))
	}
	return domain.Report[domain.SessionOccupancy]{
		Data: domain.SessionOccupancy{
			SessionID: row.ID,
			Title:     row.Title,
			Hall:      row.Hall,
			StartsAt:  row.StartsAt,
			Occupancy: row.Occupancy,
			FreeSeats: row.FreeSeats,
		},
		SQL: sessionOccupancyReport.sql,
	}, nil
}

func (r *Reports) PriceLog(ctx context.Context) (domain.Report[[]domain.PriceChange], error) {
	rows, err := r.db.queries(ctx).PriceLog(ctx)
	return collect(priceLogReport, rows, err, func(row sqlcgen.PriceLogRow) domain.PriceChange {
		return domain.PriceChange{
			ID:        row.ID,
			SessionID: row.SessionID,
			Title:     row.Title,
			StartsAt:  row.StartsAt,
			OldPrice:  row.OldPrice,
			NewPrice:  row.NewPrice,
			ChangedAt: row.ChangedAt,
		}
	})
}
