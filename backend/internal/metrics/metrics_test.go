package metrics

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func scrape(t *testing.T, m *Metrics) string {
	t.Helper()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/metrics", http.NoBody))
	require.Equal(t, http.StatusOK, rec.Code)
	body, err := io.ReadAll(rec.Body)
	require.NoError(t, err)
	return string(body)
}

func TestHandler(t *testing.T) {
	m := New()
	m.SSEClients(func() int { return 3 })
	m.ObserveHTTP(http.MethodGet, "/api/v1/sessions/:id", http.StatusOK, 30*time.Millisecond)
	m.ObserveHTTP("PROPFIND", "/api/v1/*", http.StatusNotFound, time.Millisecond)

	out := scrape(t, m)

	for _, line := range []string{
		`cinema_http_request_duration_seconds_count{method="GET",route="/api/v1/sessions/:id",status="200"} 1`,
		`cinema_http_request_duration_seconds_count{method="OTHER",route="/api/v1/*",status="404"} 1`,
		`cinema_sse_clients 3`,
		`cinema_seat_locks_total{result="conflict"} 0`,
		`cinema_redis_sync_failures_total{op="sold_seats"} 0`,
		`go_goroutines `,
	} {
		assert.Contains(t, out, line)
	}
}

func TestSeatLock(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{nil, "locked"},
		{&domain.SeatsUnavailableError{Err: domain.ErrSeatLocked, SeatIDs: []int32{1}}, "conflict"},
		{&domain.SeatsUnavailableError{Err: domain.ErrSeatTaken, SeatIDs: []int32{1}}, "conflict"},
		{&domain.RateLimitError{RetryAfter: time.Second}, "rate_limited"},
		{domain.ErrSessionStarted, "failed"},
		{errors.New("redis: connection refused"), "failed"},
	}
	for _, tt := range tests {
		m := New()
		m.SeatLock(tt.err)
		assert.InDelta(t, 1, testutil.ToFloat64(m.seatLocks.WithLabelValues(tt.want)), 0, "%v", tt.err)
	}
}

func TestCheckout(t *testing.T) {
	tests := []struct {
		err  error
		want string
	}{
		{nil, "paid"},
		{domain.ErrLockExpired, "lock_expired"},
		{domain.ErrSeatTaken, "failed"},
	}
	for _, tt := range tests {
		m := New()
		m.Checkout(tt.err)
		assert.InDelta(t, 1, testutil.ToFloat64(m.checkouts.WithLabelValues(tt.want)), 0, "%v", tt.err)
	}
}

func TestCacheLookup(t *testing.T) {
	m := New()
	m.CacheLookup("sold_seats", true, nil)
	m.CacheLookup("sold_seats", false, nil)
	m.CacheLookup("sold_seats", false, nil)
	m.CacheLookup("session_card", false, errors.New("redis: i/o timeout"))

	assert.InDelta(t, 1, testutil.ToFloat64(m.cache.WithLabelValues("sold_seats", "hit")), 0)
	assert.InDelta(t, 2, testutil.ToFloat64(m.cache.WithLabelValues("sold_seats", "miss")), 0)
	assert.InDelta(t, 1, testutil.ToFloat64(m.cache.WithLabelValues("session_card", "error")), 0)
}

func TestTickets(t *testing.T) {
	m := New()
	m.TicketsSold(3)
	m.TicketsSold(2)
	m.TicketsRefunded(2)

	assert.InDelta(t, 5, testutil.ToFloat64(m.sold), 0)
	assert.InDelta(t, 2, testutil.ToFloat64(m.refunded), 0)
}
