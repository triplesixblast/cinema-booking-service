package httpapi

import (
	"bytes"
	"log/slog"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/metrics"
)

func TestMetrics(t *testing.T) {
	var logs bytes.Buffer
	s := NewServer(testConfig(), logging.New(&logs, slog.LevelDebug), Deps{
		Auth:     tokenAuth{},
		Sessions: &fakeSessionService{err: domain.ErrNotFound},
		Metrics:  metrics.New(),
	})

	do(t, s, http.MethodGet, "/api/v1/sessions/4", nil)
	do(t, s, http.MethodGet, "/api/v1/sessions/5", nil)
	do(t, s, http.MethodGet, "/api/v1/sessions/4/events", nil)
	do(t, s, http.MethodGet, "/api/v1/no-such-path", nil)
	do(t, s, http.MethodGet, "/no/such/path", nil)
	do(t, s, http.MethodGet, "/other-path", nil)
	do(t, s, http.MethodGet, "/healthz", nil)
	rec := do(t, s, http.MethodGet, "/metrics", nil)

	require.Equal(t, http.StatusOK, rec.Code)
	out := rec.Body.String()
	for _, line := range []string{
		`cinema_http_request_duration_seconds_count{method="GET",route="/api/v1/sessions/:id",status="404"} 2`,
		`cinema_http_request_duration_seconds_count{method="GET",route="/api/v1/*",status="404"} 1`,
		`cinema_http_request_duration_seconds_count{method="GET",route="unmatched",status="404"} 2`,
	} {
		assert.Contains(t, out, line, "статус от errorHandler, адреса одного маршрута в одном ряду")
	}
	assert.NotContains(t, out, `route="/api/v1/sessions/:id/events"`, "поток SSE не замеряется")
	assert.NotContains(t, out, `route="/healthz"`)
	assert.NotContains(t, out, `route="/metrics"`)
	assert.NotContains(t, logs.String(), "/metrics", "сбор метрик не пишется в лог")
}

func TestNoMetricsWithoutDeps(t *testing.T) {
	s, _ := newTestServer(t, testConfig(), nil)

	assert.Equal(t, http.StatusNotFound, do(t, s, http.MethodGet, "/metrics", nil).Code)
}
