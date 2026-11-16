package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
)

func testConfig() Config {
	return Config{
		Addr:              "127.0.0.1:0",
		ReadHeaderTimeout: time.Second,
		ReadTimeout:       time.Second,
		IdleTimeout:       time.Second,
		RequestTimeout:    time.Second,
		ShutdownTimeout:   2 * time.Second,
	}
}

func newTestServer(t *testing.T, cfg Config, checks map[string]Checker) (*Server, *bytes.Buffer) {
	t.Helper()
	var logs bytes.Buffer
	return NewServer(cfg, logging.New(&logs, slog.LevelDebug), Deps{Checks: checks}), &logs
}

func do(t *testing.T, s *Server, method, target string, header http.Header) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody)
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	return rec
}

func decodeJSON[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var v T
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v), rec.Body.String())
	return v
}

func okCheck() Checker { return CheckFunc(func(context.Context) error { return nil }) }
func failCheck() Checker {
	return CheckFunc(func(context.Context) error { return errors.New("connection refused") })
}

func TestHealthz(t *testing.T) {
	s, _ := newTestServer(t, testConfig(), nil)

	rec := do(t, s, http.MethodGet, "/healthz", nil)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, healthResponse{Status: statusOK}, decodeJSON[healthResponse](t, rec))
}

func TestReadyz(t *testing.T) {
	tests := []struct {
		name       string
		checks     map[string]Checker
		drain      bool
		wantCode   int
		wantStatus string
		wantChecks map[string]string
	}{
		{
			name:       "all dependencies up",
			checks:     map[string]Checker{"postgres": okCheck(), "redis": okCheck()},
			wantCode:   http.StatusOK,
			wantStatus: statusOK,
			wantChecks: map[string]string{"postgres": statusOK, "redis": statusOK},
		},
		{
			name:       "one dependency down",
			checks:     map[string]Checker{"postgres": okCheck(), "redis": failCheck()},
			wantCode:   http.StatusServiceUnavailable,
			wantStatus: statusUnavailable,
			wantChecks: map[string]string{"postgres": statusOK, "redis": statusFail},
		},
		{
			name:       "shutting down",
			checks:     map[string]Checker{"postgres": okCheck()},
			drain:      true,
			wantCode:   http.StatusServiceUnavailable,
			wantStatus: statusDraining,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestServer(t, testConfig(), tt.checks)
			s.draining.Store(tt.drain)

			rec := do(t, s, http.MethodGet, "/readyz", nil)

			assert.Equal(t, tt.wantCode, rec.Code)
			got := decodeJSON[healthResponse](t, rec)
			assert.Equal(t, tt.wantStatus, got.Status)
			assert.Equal(t, tt.wantChecks, got.Checks)
		})
	}
}

func TestReadyzDoesNotLeakErrorDetails(t *testing.T) {
	s, logs := newTestServer(t, testConfig(), map[string]Checker{"redis": failCheck()})

	rec := do(t, s, http.MethodGet, "/readyz", nil)

	assert.NotContains(t, rec.Body.String(), "connection refused")
	assert.Contains(t, logs.String(), "connection refused")
}

func TestRequestID(t *testing.T) {
	tests := []struct {
		name     string
		incoming string
		keep     bool
	}{
		{"generated when missing", "", false},
		{"kept when valid", "trace-123_abc.def", true},
		{"replaced when it contains unsafe characters", "id\" injected=1", false},
		{"replaced when too long", strings.Repeat("a", maxHeaderTokenLen+1), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, _ := newTestServer(t, testConfig(), nil)
			var seen string
			s.echo.GET("/probe", func(c *echo.Context) error {
				seen = logging.RequestID(c.Request().Context())
				return c.NoContent(http.StatusNoContent)
			})
			header := http.Header{}
			if tt.incoming != "" {
				header.Set(echo.HeaderXRequestID, tt.incoming)
			}

			rec := do(t, s, http.MethodGet, "/probe", header)

			got := rec.Header().Get(echo.HeaderXRequestID)
			require.NotEmpty(t, got)
			assert.Equal(t, got, seen, "context and response header must carry the same id")
			if tt.keep {
				assert.Equal(t, tt.incoming, got)
			} else {
				assert.NotEqual(t, tt.incoming, got)
				assert.True(t, validHeaderToken(got))
			}
		})
	}
}

func TestErrorResponses(t *testing.T) {
	cfg := testConfig()
	cfg.RequestTimeout = 20 * time.Millisecond
	s, logs := newTestServer(t, cfg, nil)
	s.echo.GET("/panic", func(*echo.Context) error { panic("boom") })
	s.echo.GET("/slow", func(c *echo.Context) error {
		<-c.Request().Context().Done()
		return fmt.Errorf("wait for data: %w", c.Request().Context().Err())
	})

	tests := []struct {
		name     string
		method   string
		target   string
		wantCode int
		wantErr  string
	}{
		{"unknown route", http.MethodGet, "/nope", http.StatusNotFound, "not_found"},
		{"wrong method", http.MethodPost, "/healthz", http.StatusMethodNotAllowed, "method_not_allowed"},
		{"panic", http.MethodGet, "/panic", http.StatusInternalServerError, "internal"},
		{"request timeout", http.MethodGet, "/slow", http.StatusServiceUnavailable, "timeout"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := do(t, s, tt.method, tt.target, nil)

			assert.Equal(t, tt.wantCode, rec.Code)
			body := decodeJSON[errorBody](t, rec)
			assert.Equal(t, tt.wantErr, body.Error.Code)
			assert.NotEmpty(t, body.Error.Message)
		})
	}

	assert.Contains(t, logs.String(), "boom", "panic must be logged")
	assert.Contains(t, logs.String(), `"request_id"`)
}

func TestResolveError(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{"wrapped deadline", fmt.Errorf("query: %w", context.DeadlineExceeded), http.StatusServiceUnavailable, "timeout"},
		{"client canceled", context.Canceled, statusClientClosedRequest, "request_canceled"},
		{"echo sentinel", echo.ErrNotFound, http.StatusNotFound, "not_found"},
		{"wrapped echo error", fmt.Errorf("limit: %w", echo.ErrTooManyRequests), http.StatusTooManyRequests, "too_many_requests"},
		{"echo http error", echo.NewHTTPError(http.StatusBadRequest, "bad json"), http.StatusBadRequest, "bad_request"},
		{"unknown error", errors.New("db is on fire"), http.StatusInternalServerError, "internal"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := resolveError(tt.err)
			assert.Equal(t, tt.wantStatus, got.status)
			assert.Equal(t, tt.wantCode, got.code)
		})
	}
}

func TestCORS(t *testing.T) {
	cfg := testConfig()
	cfg.CORSOrigins = []string{"http://localhost:5173"}
	s, _ := newTestServer(t, cfg, nil)

	preflight := func(origin string) *httptest.ResponseRecorder {
		return do(t, s, http.MethodOptions, "/healthz", http.Header{
			"Origin":                        {origin},
			"Access-Control-Request-Method": {http.MethodGet},
		})
	}

	allowed := preflight("http://localhost:5173")
	assert.Equal(t, "http://localhost:5173", allowed.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "true", allowed.Header().Get("Access-Control-Allow-Credentials"))

	denied := preflight("http://evil.example")
	assert.Empty(t, denied.Header().Get("Access-Control-Allow-Origin"))
}

func TestServeGracefulShutdown(t *testing.T) {
	s, _ := newTestServer(t, testConfig(), nil)
	started := make(chan struct{})
	s.echo.GET("/work", func(c *echo.Context) error {
		close(started)
		time.Sleep(200 * time.Millisecond)
		return c.String(http.StatusOK, "done")
	})

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := "http://" + ln.Addr().String()

	ctx, cancel := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- s.Serve(ctx, ln) }()

	type result struct {
		status int
		body   string
		err    error
	}
	inflight := make(chan result, 1)
	go func() {
		resp, err := get(t, addr+"/work")
		if err != nil {
			inflight <- result{err: err}
			return
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		inflight <- result{status: resp.StatusCode, body: string(body), err: err}
	}()

	<-started
	cancel()

	res := <-inflight
	require.NoError(t, res.err, "in-flight request must complete during shutdown")
	assert.Equal(t, http.StatusOK, res.status)
	assert.Equal(t, "done", res.body)

	select {
	case err := <-served:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("Serve did not return after shutdown")
	}

	resp, err := get(t, addr+"/healthz")
	if err == nil {
		_ = resp.Body.Close()
	}
	assert.Error(t, err, "server must not accept connections after shutdown")
}

// get делает GET с контекстом теста. сам тест не валит,
// поэтому его можно вызывать из отдельной горутины.
func get(t *testing.T, url string) (*http.Response, error) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	return http.DefaultClient.Do(req)
}
