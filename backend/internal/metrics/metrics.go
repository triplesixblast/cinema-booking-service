package metrics

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

const namespace = "cinema"

// известные значения меток заводятся сразу с нулём: если ряд появится уже с единицей,
// rate и increase первое событие не увидят
var (
	lockResults     = []string{"locked", "conflict", "rate_limited", "failed"}
	checkoutResults = []string{"paid", "lock_expired", "failed"}
	caches          = []string{"session_card", "sold_seats"}
	cacheResults    = []string{"hit", "miss", "error"}
	syncOps         = []string{"sold_seats", "seat_locks", "top_movies", "seat_events", "idempotency", "session_cache"}
)

type Metrics struct {
	registry  *prometheus.Registry
	http      *prometheus.HistogramVec
	seatLocks *prometheus.CounterVec
	checkouts *prometheus.CounterVec
	sold      prometheus.Counter
	refunded  prometheus.Counter
	cache     *prometheus.CounterVec
	redisSync *prometheus.CounterVec
}

func New() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		http: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: namespace,
			Name:      "http_request_duration_seconds",
			Help:      "HTTP request latency by route template and response status. SSE streams are not observed.",
			Buckets:   prometheus.DefBuckets,
		}, []string{"method", "route", "status"}),
		seatLocks: counterVec("seat_locks_total",
			"Seat lock attempts: locked, conflict (seat sold or held by another customer), rate_limited, failed.", "result"),
		checkouts: counterVec("checkouts_total",
			"Purchases of locked seats: paid, lock_expired, failed. Idempotent replays are not counted.", "result"),
		sold:     counter("tickets_sold_total", "Tickets sold."),
		refunded: counter("tickets_refunded_total", "Tickets refunded."),
		cache:    counterVec("cache_requests_total", "Redis cache lookups: hit, miss, error.", "cache", "result"),
		redisSync: counterVec("redis_sync_failures_total",
			"Redis updates lost after the change was already made: the cache or seat map stays stale until it expires or is reconciled.", "op"),
	}
	m.registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
		m.http, m.seatLocks, m.checkouts, m.sold, m.refunded, m.cache, m.redisSync,
	)

	for _, r := range lockResults {
		m.seatLocks.WithLabelValues(r)
	}
	for _, r := range checkoutResults {
		m.checkouts.WithLabelValues(r)
	}
	for _, c := range caches {
		for _, r := range cacheResults {
			m.cache.WithLabelValues(c, r)
		}
	}
	for _, op := range syncOps {
		m.redisSync.WithLabelValues(op)
	}
	return m
}

func counter(name, help string) prometheus.Counter {
	return prometheus.NewCounter(prometheus.CounterOpts{Namespace: namespace, Name: name, Help: help})
}

func counterVec(name, help string, labels ...string) *prometheus.CounterVec {
	return prometheus.NewCounterVec(prometheus.CounterOpts{Namespace: namespace, Name: name, Help: help}, labels)
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{Registry: m.registry})
}

// count вызывается при каждом сборе метрик
func (m *Metrics) SSEClients(count func() int) {
	m.registry.MustRegister(prometheus.NewGaugeFunc(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "sse_clients",
		Help:      "Open seat map SSE streams.",
	}, func() float64 { return float64(count()) }))
}

// ObserveHTTP ждёт в route шаблон маршрута, а не адрес из запроса, иначе рядов будет без счёта
func (m *Metrics) ObserveHTTP(method, route string, status int, elapsed time.Duration) {
	m.http.WithLabelValues(knownMethod(method), route, strconv.Itoa(status)).Observe(elapsed.Seconds())
}

// метод присылает клиент, поэтому всё нестандартное сводится в один ряд
func knownMethod(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions:
		return method
	default:
		return "OTHER"
	}
}

func (m *Metrics) SeatLock(err error) {
	result := "failed"
	switch {
	case err == nil:
		result = "locked"
	case errors.Is(err, domain.ErrSeatLocked), errors.Is(err, domain.ErrSeatTaken):
		result = "conflict"
	case errors.Is(err, domain.ErrTooManyRequests):
		result = "rate_limited"
	}
	m.seatLocks.WithLabelValues(result).Inc()
}

func (m *Metrics) Checkout(err error) {
	result := "failed"
	switch {
	case err == nil:
		result = "paid"
	case errors.Is(err, domain.ErrLockExpired):
		result = "lock_expired"
	}
	m.checkouts.WithLabelValues(result).Inc()
}

func (m *Metrics) TicketsSold(n int)     { m.sold.Add(float64(n)) }
func (m *Metrics) TicketsRefunded(n int) { m.refunded.Add(float64(n)) }

func (m *Metrics) CacheLookup(cache string, hit bool, err error) {
	result := "miss"
	switch {
	case err != nil:
		result = "error"
	case hit:
		result = "hit"
	}
	m.cache.WithLabelValues(cache, result).Inc()
}

func (m *Metrics) RedisSyncFailed(op string) {
	m.redisSync.WithLabelValues(op).Inc()
}
