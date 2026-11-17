package httpapi

import (
	"bufio"
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type fakeFeed struct {
	events       chan domain.SeatEvent
	subscribed   chan int32
	unsubscribed chan struct{}
	once         sync.Once
}

func newFakeFeed() *fakeFeed {
	return &fakeFeed{
		events:       make(chan domain.SeatEvent, 1),
		subscribed:   make(chan int32, 1),
		unsubscribed: make(chan struct{}),
	}
}

func (f *fakeFeed) Subscribe(sessionID int32) (<-chan domain.SeatEvent, func()) {
	f.subscribed <- sessionID
	return f.events, func() { f.once.Do(func() { close(f.unsubscribed) }) }
}

type liveServer struct {
	url    string
	stop   context.CancelFunc
	served chan error
}

// таймауты и остановку ResponseRecorder не моделирует, поэтому сервер настоящий
func startLiveServer(t *testing.T, feed *fakeFeed) liveServer {
	t.Helper()
	cfg := testConfig()
	cfg.ReadTimeout = 50 * time.Millisecond
	cfg.RequestTimeout = 50 * time.Millisecond
	cfg.SSEHeartbeat = 20 * time.Millisecond
	s := NewServer(cfg, slog.New(slog.DiscardHandler), Deps{Sessions: &fakeSessionService{}, Feed: feed})

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	served := make(chan error, 1)
	go func() { served <- s.Serve(ctx, ln) }()
	return liveServer{url: "http://" + ln.Addr().String() + "/api/v1/sessions/4/events", stop: cancel, served: served}
}

func openStream(t *testing.T, url string) (io.Closer, *bufio.Reader) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	t.Cleanup(cancel)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	require.NoError(t, err)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	t.Cleanup(func() { _ = resp.Body.Close() })

	require.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, "text/event-stream", resp.Header.Get("Content-Type"))
	assert.Equal(t, "no-cache", resp.Header.Get("Cache-Control"))
	return resp.Body, bufio.NewReader(resp.Body)
}

// readFrame читает кадр SSE до пустой строки
func readFrame(r *bufio.Reader) (string, error) {
	var lines []string
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return "", err
		}
		if line = strings.TrimSuffix(line, "\n"); line == "" {
			return strings.Join(lines, "\n"), nil
		}
		lines = append(lines, line)
	}
}

func waitClosed(t *testing.T, ch <-chan struct{}, msg string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatal(msg)
	}
}

func TestSeatEventsStream(t *testing.T) {
	feed := newFakeFeed()
	srv := startLiveServer(t, feed)
	_, stream := openStream(t, srv.url)
	assert.Equal(t, int32(4), <-feed.subscribed)

	frame, err := readFrame(stream)
	require.NoError(t, err)
	assert.Equal(t, "retry: 1000", frame)

	// пять пингов идут дольше таймаута запроса, и поток от него не обрывается
	for range 5 {
		frame, err = readFrame(stream)
		require.NoError(t, err)
		assert.Equal(t, ": ping", frame)
	}

	feed.events <- domain.SeatEvent{Type: domain.EventSeatLocked, SessionID: 4, SeatIDs: []int32{12, 14}}
	for frame == ": ping" {
		frame, err = readFrame(stream)
		require.NoError(t, err)
	}
	assert.Equal(t, "event: seat_locked\ndata: {\"session_id\":4,\"seat_ids\":[12,14]}", frame)
}

func TestSeatEventsStreamEnds(t *testing.T) {
	t.Run("хаб отключил отставшего клиента", func(t *testing.T) {
		feed := newFakeFeed()
		_, stream := openStream(t, startLiveServer(t, feed).url)

		close(feed.events)

		_, err := io.Copy(io.Discard, stream)
		require.NoError(t, err, "поток должен закончиться")
		waitClosed(t, feed.unsubscribed, "клиент не отписан")
	})

	t.Run("клиент ушёл", func(t *testing.T) {
		feed := newFakeFeed()
		body, _ := openStream(t, startLiveServer(t, feed).url)

		require.NoError(t, body.Close())

		waitClosed(t, feed.unsubscribed, "ушедший клиент не отписан")
	})

	t.Run("сервер останавливается", func(t *testing.T) {
		feed := newFakeFeed()
		srv := startLiveServer(t, feed)
		_, stream := openStream(t, srv.url)

		srv.stop()

		_, err := io.Copy(io.Discard, stream)
		require.NoError(t, err, "поток должен закончиться")
		select {
		case err := <-srv.served:
			require.NoError(t, err)
		case <-time.After(time.Second):
			t.Fatal("остановка ждёт открытый поток")
		}
	})
}

func TestSeatEventsUnknownSession(t *testing.T) {
	feed := newFakeFeed()
	s := NewServer(testConfig(), slog.New(slog.DiscardHandler),
		Deps{Sessions: &fakeSessionService{err: domain.ErrNotFound}, Feed: feed})

	for _, target := range []string{"/api/v1/sessions/99/events", "/api/v1/sessions/abc/events"} {
		rec := do(t, s, http.MethodGet, target, nil)
		assert.Equal(t, http.StatusNotFound, rec.Code, target)
	}
	assert.Empty(t, feed.subscribed, "на несуществующий сеанс не подписываемся")
}
