//go:build integration

package integration

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	goredis "github.com/redis/go-redis/v9"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/metrics"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/booking"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/service/catalog"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/redis"
)

const (
	postgresImage = "postgres:16"
	redisImage    = "redis:7"
	movieDuration = 100 // минут, плюс 15 на уборку зала
)

var (
	pool    *pgxpool.Pool
	rdb     *goredis.Client
	db      *postgres.DB
	loc     *time.Location
	movieID int32
	seq     atomic.Int32
	discard = slog.New(slog.DiscardHandler)
)

func TestMain(m *testing.M) {
	code, err := run(m)
	if err != nil {
		fmt.Fprintln(os.Stderr, "integration tests:", err)
		code = 1
	}
	os.Exit(code)
}

func run(m *testing.M) (int, error) {
	ctx := context.Background()

	pg, err := tcpostgres.Run(ctx, postgresImage,
		tcpostgres.WithDatabase("cinema"),
		tcpostgres.WithUsername("cinema"),
		tcpostgres.WithPassword("cinema"),
		tcpostgres.BasicWaitStrategies(),
	)
	defer terminate(pg)
	if err != nil {
		return 0, fmt.Errorf("start postgres: %w", err)
	}
	rc, err := tcredis.Run(ctx, redisImage)
	defer terminate(rc)
	if err != nil {
		return 0, fmt.Errorf("start redis: %w", err)
	}

	dsn, err := pg.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		return 0, err
	}
	addr, err := rc.Endpoint(ctx, "")
	if err != nil {
		return 0, err
	}
	if loc, err = time.LoadLocation("Europe/Moscow"); err != nil {
		return 0, err
	}

	pool, err = postgres.NewPool(ctx, postgres.PoolOptions{DSN: dsn, MaxConns: 20, Location: loc, ConnectTimeout: 10 * time.Second})
	if err != nil {
		return 0, err
	}
	defer pool.Close()
	if err := prepareDB(ctx); err != nil {
		return 0, err
	}

	rdb, err = redis.NewClient(ctx, redis.ClientOptions{Addr: addr, Timeout: 5 * time.Second})
	if err != nil {
		return 0, err
	}
	defer rdb.Close()

	return m.Run(), nil
}

func prepareDB(ctx context.Context) error {
	migrator, err := postgres.NewMigrator(pool, discard)
	if err != nil {
		return err
	}
	defer migrator.Close()
	if err := migrator.Up(ctx); err != nil {
		return err
	}
	// из сида нужны коэффициенты цен мест, остальное тесты создают себе сами
	if err := postgres.Seed(ctx, pool, discard); err != nil {
		return err
	}

	db = postgres.NewDB(pool)
	movie, err := postgres.NewMovies(db).Create(ctx, domain.MovieInput{
		Title:       "Интеграционный тест",
		DurationMin: movieDuration,
		AgeRating:   "12+",
	})
	movieID = movie.ID
	return err
}

func terminate(c testcontainers.Container) {
	if err := testcontainers.TerminateContainer(c); err != nil {
		fmt.Fprintln(os.Stderr, "terminate container:", err)
	}
}

func newBooking(lockTTL time.Duration) *booking.Service {
	m := metrics.New()
	catalogService := catalog.NewService(catalog.Deps{
		Movies:    postgres.NewMovies(db),
		Genres:    postgres.NewGenres(db),
		Halls:     postgres.NewHalls(db),
		Customers: postgres.NewCustomers(db),
		Sessions:  postgres.NewSessions(db),
		Cache:     redis.NewSessionCache(rdb, loc),
		Metrics:   m,
		Location:  loc,
		Log:       discard,
	})
	return booking.NewService(booking.Deps{
		Sessions:    catalogService,
		Seats:       postgres.NewSeats(db),
		Orders:      postgres.NewOrders(db),
		Locks:       redis.NewSeatLocks(rdb),
		Sold:        redis.NewSoldSeats(rdb),
		Limiter:     redis.NewRateLimiter(rdb),
		Events:      redis.NewSeatEvents(rdb),
		Idempotency: redis.NewIdempotency(rdb),
		Top:         redis.NewTopMovies(rdb),
		Metrics:     m,
		LockTTL:     lockTTL,
		LockLimit:   1000,
		Location:    loc,
		Log:         discard,
	})
}

// у каждого теста свой зал, поэтому его сеансы не пересекаются с чужими
func newHall(t *testing.T, seats int32) int32 {
	t.Helper()
	hall, err := postgres.NewHalls(db).Create(t.Context(),
		domain.HallInput{Name: fmt.Sprintf("Тестовый зал %d", seq.Add(1)), Type: domain.Hall2D},
		[]domain.SeatRow{{Seats: seats, Type: domain.SeatStandard}})
	require.NoError(t, err)
	return hall.ID
}

func sessionInput(hallID int32, startsAt time.Time) domain.SessionInput {
	return domain.SessionInput{MovieID: movieID, HallID: hallID, StartsAt: startsAt, BasePrice: decimal.NewFromInt(300)}
}

// newSession создаёт сеанс в новом зале и возвращает его места
func newSession(t *testing.T, startsIn time.Duration, seats int32) (int32, []int32) {
	t.Helper()
	session, err := postgres.NewSessions(db).Create(t.Context(), sessionInput(newHall(t, seats), time.Now().Add(startsIn)))
	require.NoError(t, err)
	list, err := postgres.NewSeats(db).SessionSeats(t.Context(), session.ID)
	require.NoError(t, err)
	ids := make([]int32, len(list))
	for i, s := range list {
		ids[i] = s.ID
	}
	return session.ID, ids
}

func newCustomers(t *testing.T, n int) []int32 {
	t.Helper()
	ids := make([]int32, n)
	for i := range ids {
		c, err := postgres.NewCustomers(db).Create(t.Context(), domain.Customer{
			FullName:     "Тестовый клиент",
			Email:        fmt.Sprintf("test%d@cinema.test", seq.Add(1)),
			PasswordHash: "-",
			Role:         domain.RoleCustomer,
		})
		require.NoError(t, err)
		ids[i] = c.ID
	}
	return ids
}

func newCustomer(t *testing.T) int32 {
	t.Helper()
	return newCustomers(t, 1)[0]
}

func checkoutInput(customerID, sessionID int32, seatIDs []int32, key string) domain.CheckoutInput {
	return domain.CheckoutInput{CustomerID: customerID, IdempotencyKey: key, SessionID: sessionID, SeatIDs: seatIDs}
}

func newKey() string {
	return fmt.Sprintf("key-%d", seq.Add(1))
}

// buy блокирует места и сразу их оплачивает
func buy(t *testing.T, svc *booking.Service, customerID, sessionID int32, seatIDs []int32) domain.Order {
	t.Helper()
	_, err := svc.Lock(t.Context(), customerID, sessionID, seatIDs)
	require.NoError(t, err)
	order, err := svc.Checkout(t.Context(), checkoutInput(customerID, sessionID, seatIDs, newKey()))
	require.NoError(t, err)
	return order
}

func seatStatuses(t *testing.T, svc *booking.Service, sessionID, customerID int32) map[int32]domain.SeatStatus {
	t.Helper()
	states, err := svc.SeatMap(t.Context(), sessionID, customerID)
	require.NoError(t, err)
	out := make(map[int32]domain.SeatStatus, len(states))
	for _, s := range states {
		out[s.ID] = s.Status
	}
	return out
}

func ordersCount(t *testing.T, svc *booking.Service, customerID int32) int64 {
	t.Helper()
	page, err := svc.Orders(t.Context(), customerID, domain.ListQuery{Limit: 100})
	require.NoError(t, err)
	return page.Total
}
