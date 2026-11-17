//go:build integration

package integration

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
)

func TestReports(t *testing.T) {
	ctx := t.Context()
	reports := postgres.NewReports(db)
	sessions := postgres.NewSessions(db)

	sessionID, seats := newSession(t, 3*time.Hour, 4)
	customers := newCustomers(t, 2)
	buyer, idle := customers[0], customers[1]
	order := buy(t, newBooking(time.Minute), buyer, sessionID, seats[:2])
	buyerInfo, err := postgres.NewCustomers(db).ByID(ctx, buyer)
	require.NoError(t, err)
	session, err := sessions.ByID(ctx, sessionID)
	require.NoError(t, err)

	assertSQL := func(t *testing.T, sql string) {
		t.Helper()
		assert.True(t, strings.HasPrefix(sql, "SELECT "), sql)
	}

	t.Run("customer tickets", func(t *testing.T) {
		rep, err := reports.CustomerTickets(ctx, buyerInfo.Email)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		prices := make(map[int32]decimal.Decimal, len(order.Tickets))
		for _, tk := range order.Tickets {
			prices[tk.ID] = tk.Price
		}
		require.Len(t, rep.Data, len(prices))
		for _, row := range rep.Data {
			assert.Equal(t, order.ID, row.OrderID)
			assert.Equal(t, sessionID, row.SessionID)
			assert.True(t, prices[row.TicketID].Equal(row.Price), "билет %d", row.TicketID)
		}
	})

	t.Run("revenue by hall", func(t *testing.T) {
		rep, err := reports.RevenueByHall(ctx)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		i := slices.IndexFunc(rep.Data, func(h domain.HallRevenue) bool { return h.ID == session.Hall.ID })
		require.GreaterOrEqual(t, i, 0, "зал с проданными билетами есть в отчёте")
		hall := rep.Data[i]
		assert.Equal(t, int64(2), hall.Tickets)
		assert.True(t, order.Total.Equal(hall.Revenue), hall.Revenue.String())
		assert.True(t, order.Total.Div(decimal.NewFromInt(2)).Round(2).Equal(hall.AvgPrice), hall.AvgPrice.String())
	})

	t.Run("seat types", func(t *testing.T) {
		rep, err := reports.SeatTypeSales(ctx)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		i := slices.IndexFunc(rep.Data, func(s domain.SeatTypeSales) bool { return s.SeatType == domain.SeatStandard })
		require.GreaterOrEqual(t, i, 0)
		assert.GreaterOrEqual(t, rep.Data[i].Sold, int64(2))
	})

	t.Run("top customers", func(t *testing.T) {
		rep, err := reports.TopCustomers(ctx)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		require.NotEmpty(t, rep.Data)
		assert.Equal(t, int64(1), rep.Data[0].Place)
		for i := 1; i < len(rep.Data); i++ {
			prev, cur := rep.Data[i-1], rep.Data[i]
			assert.LessOrEqual(t, prev.Place, cur.Place)
			assert.True(t, prev.Spent.GreaterThanOrEqual(cur.Spent))
			assert.LessOrEqual(t, cur.Place, int64(10))
		}
	})

	t.Run("customers without orders", func(t *testing.T) {
		rep, err := reports.CustomersWithoutOrders(ctx)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		has := func(id int32) bool {
			return slices.ContainsFunc(rep.Data, func(c domain.CustomerContact) bool { return c.ID == id })
		}
		assert.True(t, has(idle))
		assert.False(t, has(buyer))
	})

	t.Run("occupancy", func(t *testing.T) {
		rep, err := reports.SessionOccupancy(ctx, sessionID)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		assert.Equal(t, sessionID, rep.Data.SessionID)
		assert.Equal(t, session.Hall.Name, rep.Data.Hall)
		assert.True(t, decimal.NewFromInt(50).Equal(rep.Data.Occupancy), rep.Data.Occupancy.String())
		assert.Equal(t, int64(2), rep.Data.FreeSeats)

		_, err = reports.SessionOccupancy(ctx, 1<<30)
		assert.ErrorIs(t, err, domain.ErrNotFound)
	})

	t.Run("price log", func(t *testing.T) {
		in := sessionInput(session.Hall.ID, session.StartsAt)
		in.BasePrice = decimal.NewFromInt(350)
		_, err := sessions.Update(ctx, sessionID, in)
		require.NoError(t, err)

		rep, err := reports.PriceLog(ctx)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		require.NotEmpty(t, rep.Data)
		last := rep.Data[0]
		assert.Equal(t, sessionID, last.SessionID)
		assert.True(t, decimal.NewFromInt(300).Equal(last.OldPrice))
		assert.True(t, decimal.NewFromInt(350).Equal(last.NewPrice))
		assert.WithinDuration(t, time.Now(), last.ChangedAt, time.Minute)
	})

	t.Run("movies above average", func(t *testing.T) {
		_, err := postgres.NewMovieRevenue(db).Refresh(ctx)
		require.NoError(t, err)
		rep, err := reports.MoviesAboveAverage(ctx)
		require.NoError(t, err)
		assertSQL(t, rep.SQL)
		require.NotEmpty(t, rep.Data, "после покупки выручка есть не у всех фильмов")
		for i := 1; i < len(rep.Data); i++ {
			assert.True(t, rep.Data[i-1].Revenue.GreaterThanOrEqual(rep.Data[i].Revenue))
		}
	})
}
