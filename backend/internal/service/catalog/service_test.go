package catalog

import (
	"bytes"
	"context"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

type fakeMovies struct {
	MovieRepository
	query domain.ListQuery
	input domain.MovieInput
}

func (f *fakeMovies) List(_ context.Context, q domain.ListQuery) (domain.Page[domain.Movie], error) {
	f.query = q
	return domain.Page[domain.Movie]{}, nil
}

func (f *fakeMovies) Create(_ context.Context, in domain.MovieInput) (domain.Movie, error) {
	f.input = in
	return domain.Movie{ID: 1, Title: in.Title}, nil
}

func (f *fakeMovies) Update(_ context.Context, _ int32, in domain.MovieInput) (domain.Movie, error) {
	f.input = in
	return domain.Movie{ID: 1, Title: in.Title}, nil
}

type fakeGenres struct {
	GenreRepository
	name string
}

func (f *fakeGenres) Create(_ context.Context, name string) (domain.Genre, error) {
	f.name = name
	return domain.Genre{ID: 1, Name: name}, nil
}

type fakeHalls struct {
	HallRepository
	input domain.HallInput
	rows  []domain.SeatRow
}

func (f *fakeHalls) Create(_ context.Context, in domain.HallInput, rows []domain.SeatRow) (domain.Hall, error) {
	f.input, f.rows = in, rows
	return domain.Hall{ID: 1, Name: in.Name, Type: in.Type}, nil
}

type fakeCustomers struct {
	CustomerRepository
	roles     map[int32]domain.Role
	query     domain.ListQuery
	updatedID int32
	update    *domain.CustomerUpdate
	deletedID int32
}

func (f *fakeCustomers) List(_ context.Context, q domain.ListQuery) (domain.Page[domain.Customer], error) {
	f.query = q
	return domain.Page[domain.Customer]{}, nil
}

func (f *fakeCustomers) ByID(_ context.Context, id int32) (domain.Customer, error) {
	role, ok := f.roles[id]
	if !ok {
		return domain.Customer{}, domain.ErrNotFound
	}
	return domain.Customer{ID: id, Role: role}, nil
}

func (f *fakeCustomers) Update(_ context.Context, id int32, in domain.CustomerUpdate) (domain.Customer, error) {
	f.updatedID, f.update = id, &in
	return domain.Customer{ID: id, Email: in.Email, Role: in.Role}, nil
}

func (f *fakeCustomers) Delete(_ context.Context, id int32) error {
	f.deletedID = id
	return nil
}

type cacheLookup struct {
	cache string
	hit   bool
	err   error
}

// карточку сеанса читают параллельно
type fakeMetrics struct {
	mu         sync.Mutex
	lookups    []cacheLookup
	syncFailed []string
}

func (f *fakeMetrics) CacheLookup(cache string, hit bool, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookups = append(f.lookups, cacheLookup{cache, hit, err})
}

func (f *fakeMetrics) RedisSyncFailed(op string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.syncFailed = append(f.syncFailed, op)
}

type fakes struct {
	movies    *fakeMovies
	genres    *fakeGenres
	halls     *fakeHalls
	customers *fakeCustomers
	sessions  *fakeSessions
	cache     *fakeCache
	metrics   *fakeMetrics
	logs      *bytes.Buffer
}

func newTestService() (*Service, fakes) {
	f := fakes{
		movies:    &fakeMovies{},
		genres:    &fakeGenres{},
		halls:     &fakeHalls{},
		customers: &fakeCustomers{roles: customerRoles},
		sessions:  &fakeSessions{},
		cache:     &fakeCache{items: map[int32]domain.Session{}},
		metrics:   &fakeMetrics{},
		logs:      &bytes.Buffer{},
	}
	return NewService(Deps{
		Movies:    f.movies,
		Genres:    f.genres,
		Halls:     f.halls,
		Customers: f.customers,
		Sessions:  f.sessions,
		Cache:     f.cache,
		Metrics:   f.metrics,
		Location:  msk,
		Now:       func() time.Time { return testNow },
		Log:       slog.New(slog.NewTextHandler(f.logs, nil)),
	}), f
}

var (
	root  = domain.Principal{CustomerID: 1, Role: domain.RoleRoot}
	admin = domain.Principal{CustomerID: 7, Role: domain.RoleAdmin}

	customerRoles = map[int32]domain.Role{1: domain.RoleRoot, 3: domain.RoleCustomer, 7: domain.RoleAdmin, 8: domain.RoleAdmin}
)

func TestSearchIsTrimmed(t *testing.T) {
	svc, f := newTestService()

	_, err := svc.Movies(t.Context(), domain.ListQuery{Search: "  кот ", Limit: 20, Offset: 40})
	require.NoError(t, err)
	_, err = svc.Customers(t.Context(), domain.ListQuery{Search: " ivanov\t", Limit: 5})
	require.NoError(t, err)

	assert.Equal(t, domain.ListQuery{Search: "кот", Limit: 20, Offset: 40}, f.movies.query)
	assert.Equal(t, domain.ListQuery{Search: "ivanov", Limit: 5}, f.customers.query)
}

func TestMovieInputIsTrimmed(t *testing.T) {
	svc, f := newTestService()
	in := domain.MovieInput{
		Title:       "  Дюна ",
		DurationMin: 155,
		AgeRating:   "12+",
		Description: "\n Пустыня. ",
		PosterURL:   " https://example.com/poster.jpg ",
		GenreIDs:    []int32{3, 4},
	}
	want := domain.MovieInput{Title: "Дюна", DurationMin: 155, AgeRating: "12+", Description: "Пустыня.", PosterURL: "https://example.com/poster.jpg", GenreIDs: []int32{3, 4}}

	_, err := svc.CreateMovie(t.Context(), in)
	require.NoError(t, err)
	assert.Equal(t, want, f.movies.input)

	_, err = svc.UpdateMovie(t.Context(), 1, in)
	require.NoError(t, err)
	assert.Equal(t, want, f.movies.input)
}

func TestNamesAreTrimmed(t *testing.T) {
	svc, f := newTestService()
	rows := []domain.SeatRow{{Seats: 10, Type: domain.SeatStandard}}

	_, err := svc.CreateGenre(t.Context(), " Драма ")
	require.NoError(t, err)
	_, err = svc.CreateHall(t.Context(), domain.HallInput{Name: " Зал 4 ", Type: domain.Hall3D}, rows)
	require.NoError(t, err)

	assert.Equal(t, "Драма", f.genres.name)
	assert.Equal(t, domain.HallInput{Name: "Зал 4", Type: domain.Hall3D}, f.halls.input)
	assert.Equal(t, rows, f.halls.rows)
}

func TestUpdateCustomerNormalizes(t *testing.T) {
	svc, f := newTestService()

	_, err := svc.UpdateCustomer(t.Context(), admin, 3, domain.CustomerUpdate{
		FullName: " Петров Пётр ",
		Email:    " Petrov@Mail.RU ",
		Phone:    " +79001112233 ",
		Role:     domain.RoleCustomer,
	})

	require.NoError(t, err)
	assert.Equal(t, int32(3), f.customers.updatedID)
	assert.Equal(t, &domain.CustomerUpdate{
		FullName: "Петров Пётр",
		Email:    "petrov@mail.ru",
		Phone:    "+79001112233",
		Role:     domain.RoleCustomer,
	}, f.customers.update)
}

func TestUpdateCustomerRoles(t *testing.T) {
	tests := []struct {
		name  string
		actor domain.Principal
		id    int32
		role  domain.Role
		want  error
	}{
		{"главный назначает администратора", root, 3, domain.RoleAdmin, nil},
		{"главный снимает администратора", root, 8, domain.RoleCustomer, nil},
		{"главный меняет свои данные", root, 1, domain.RoleRoot, nil},
		{"главный не снимает роль с себя", root, 1, domain.RoleAdmin, domain.ErrRootProtected},
		{"второго главного не бывает", root, 3, domain.RoleRoot, domain.ErrRootProtected},
		{"администратор меняет данные клиента", admin, 3, domain.RoleCustomer, nil},
		{"администратор меняет свои данные", admin, 7, domain.RoleAdmin, nil},
		{"администратор не назначает администраторов", admin, 3, domain.RoleAdmin, domain.ErrRootOnly},
		{"администратор не снимает роль с себя", admin, 7, domain.RoleCustomer, domain.ErrRootOnly},
		{"администратор не трогает другого администратора", admin, 8, domain.RoleAdmin, domain.ErrRootOnly},
		{"администратор не трогает главного", admin, 1, domain.RoleRoot, domain.ErrRootOnly},
		{"клиента нет", root, 99, domain.RoleCustomer, domain.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, f := newTestService()

			_, err := svc.UpdateCustomer(t.Context(), tt.actor, tt.id, domain.CustomerUpdate{Role: tt.role})

			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)
				assert.Nil(t, f.customers.update, "в базу запрос не уходит")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.id, f.customers.updatedID)
		})
	}
}

func TestDeleteCustomer(t *testing.T) {
	tests := []struct {
		name  string
		actor domain.Principal
		id    int32
		want  error
	}{
		{"администратор удаляет клиента", admin, 3, nil},
		{"главный удаляет администратора", root, 8, nil},
		{"администратор не удаляет себя", admin, 7, domain.ErrSelfAction},
		{"главный не удаляет себя", root, 1, domain.ErrSelfAction},
		{"администратор не удаляет другого администратора", admin, 8, domain.ErrRootOnly},
		{"администратор не удаляет главного", admin, 1, domain.ErrRootProtected},
		{"клиента нет", root, 99, domain.ErrNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, f := newTestService()

			err := svc.DeleteCustomer(t.Context(), tt.actor, tt.id)

			if tt.want != nil {
				require.ErrorIs(t, err, tt.want)
				assert.Zero(t, f.customers.deletedID, "в базу запрос не уходит")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.id, f.customers.deletedID)
		})
	}
}
