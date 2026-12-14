package httpapi

import (
	"bytes"
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
)

const (
	rootToken     = "root-token"
	adminToken    = "admin-token"
	customerToken = "customer-token"
)

var (
	adminPrincipal = domain.Principal{CustomerID: 7, Role: domain.RoleAdmin}

	testGenre = domain.Genre{ID: 3, Name: "Фантастика"}
	testMovie = domain.Movie{
		ID: 42, Title: "Дюна", DurationMin: 155, AgeRating: "12+", ReleaseYear: 2021,
		Genres: []domain.Genre{testGenre},
	}
	testHall = domain.Hall{ID: 4, Name: "Зал 4", Type: domain.Hall3D, SeatCount: 16}
)

// tokenAuth пускает по фиксированным токенам: главного администратора, администратора и клиента
type tokenAuth struct {
	AuthService
}

func (tokenAuth) Authenticate(token string) (domain.Principal, error) {
	switch token {
	case rootToken:
		return domain.Principal{CustomerID: 1, Role: domain.RoleRoot}, nil
	case adminToken:
		return adminPrincipal, nil
	case customerToken:
		return domain.Principal{CustomerID: 1, Role: domain.RoleCustomer}, nil
	default:
		return domain.Principal{}, domain.ErrUnauthenticated
	}
}

type fakeCatalog struct {
	err error

	called   bool
	id       int32
	query    domain.ListQuery
	movie    *domain.MovieInput
	genre    string
	hall     *domain.HallInput
	seatRows []domain.SeatRow
	actor    domain.Principal
	customer *domain.CustomerUpdate
	moviePg  domain.Page[domain.Movie]
	limit    int
}

func (f *fakeCatalog) call(id int32) { f.called, f.id = true, id }

func (f *fakeCatalog) Movies(_ context.Context, q domain.ListQuery) (domain.Page[domain.Movie], error) {
	f.called, f.query = true, q
	if f.moviePg.Items != nil {
		return f.moviePg, f.err
	}
	return domain.Page[domain.Movie]{Items: []domain.Movie{testMovie}, Total: 41}, f.err
}

func (f *fakeCatalog) Movie(_ context.Context, id int32) (domain.Movie, error) {
	f.call(id)
	return testMovie, f.err
}

func (f *fakeCatalog) CreateMovie(_ context.Context, in domain.MovieInput) (domain.Movie, error) {
	f.called, f.movie = true, &in
	return testMovie, f.err
}

func (f *fakeCatalog) UpdateMovie(_ context.Context, id int32, in domain.MovieInput) (domain.Movie, error) {
	f.call(id)
	f.movie = &in
	return testMovie, f.err
}

func (f *fakeCatalog) DeleteMovie(_ context.Context, id int32) error {
	f.call(id)
	return f.err
}

func (f *fakeCatalog) Genres(context.Context) ([]domain.Genre, error) {
	f.called = true
	return []domain.Genre{testGenre}, f.err
}

func (f *fakeCatalog) Genre(_ context.Context, id int32) (domain.Genre, error) {
	f.call(id)
	return testGenre, f.err
}

func (f *fakeCatalog) CreateGenre(_ context.Context, name string) (domain.Genre, error) {
	f.called, f.genre = true, name
	return testGenre, f.err
}

func (f *fakeCatalog) UpdateGenre(_ context.Context, id int32, name string) (domain.Genre, error) {
	f.call(id)
	f.genre = name
	return testGenre, f.err
}

func (f *fakeCatalog) DeleteGenre(_ context.Context, id int32) error {
	f.call(id)
	return f.err
}

func (f *fakeCatalog) Halls(context.Context) ([]domain.Hall, error) {
	f.called = true
	return []domain.Hall{testHall}, f.err
}

func (f *fakeCatalog) Hall(_ context.Context, id int32) (domain.Hall, error) {
	f.call(id)
	return testHall, f.err
}

func (f *fakeCatalog) CreateHall(_ context.Context, in domain.HallInput, rows []domain.SeatRow) (domain.Hall, error) {
	f.called, f.hall, f.seatRows = true, &in, rows
	return testHall, f.err
}

func (f *fakeCatalog) UpdateHall(_ context.Context, id int32, in domain.HallInput) (domain.Hall, error) {
	f.call(id)
	f.hall = &in
	return testHall, f.err
}

func (f *fakeCatalog) DeleteHall(_ context.Context, id int32) error {
	f.call(id)
	return f.err
}

func (f *fakeCatalog) Customers(_ context.Context, q domain.ListQuery) (domain.Page[domain.Customer], error) {
	f.called, f.query = true, q
	return domain.Page[domain.Customer]{Items: []domain.Customer{testCustomer}, Total: 1}, f.err
}

func (f *fakeCatalog) Customer(_ context.Context, id int32) (domain.Customer, error) {
	f.call(id)
	return testCustomer, f.err
}

func (f *fakeCatalog) UpdateCustomer(_ context.Context, actor domain.Principal, id int32,
	in domain.CustomerUpdate,
) (domain.Customer, error) {
	f.call(id)
	f.actor, f.customer = actor, &in
	return testCustomer, f.err
}

func (f *fakeCatalog) DeleteCustomer(_ context.Context, actor domain.Principal, id int32) error {
	f.call(id)
	f.actor = actor
	return f.err
}

func newCatalogServer(t *testing.T, fake *fakeCatalog) *Server {
	t.Helper()
	return NewServer(testConfig(), logging.New(&bytes.Buffer{}, slog.LevelDebug),
		Deps{Auth: tokenAuth{}, Catalog: fake})
}

func send(t *testing.T, s *Server, method, target, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	var r io.Reader
	if body != "" {
		r = strings.NewReader(body)
	}
	req := httptest.NewRequestWithContext(t.Context(), method, target, r)
	if body != "" {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	if token != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	s.echo.ServeHTTP(rec, req)
	return rec
}

func assertFields(t *testing.T, rec *httptest.ResponseRecorder, want map[string]string) {
	t.Helper()
	require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
	body := decodeJSON[errorBody](t, rec)
	assert.Equal(t, "validation_failed", body.Error.Code)
	assert.Equal(t, want, body.Error.Fields)
}

const (
	movieBody    = `{"title":"Дюна","duration_min":155,"age_rating":"12+","genre_ids":[3]}`
	genreBody    = `{"name":"Фантастика"}`
	hallBody     = `{"name":"Зал 4","hall_type":"3D","rows":[{"seats":10,"seat_type":"standard"},{"seats":6,"seat_type":"vip"}]}`
	hallEditBody = `{"name":"Зал 4","hall_type":"IMAX"}`
	customerBody = `{"full_name":"Петров Пётр","email":"petrov@mail.ru","role":"customer"}`
)

func TestCatalogAccess(t *testing.T) {
	adminRoutes := []struct {
		method, target, body string
		status               int
	}{
		{http.MethodPost, "/api/v1/movies", movieBody, http.StatusCreated},
		{http.MethodPut, "/api/v1/movies/42", movieBody, http.StatusOK},
		{http.MethodDelete, "/api/v1/movies/42", "", http.StatusNoContent},
		{http.MethodPost, "/api/v1/genres", genreBody, http.StatusCreated},
		{http.MethodPut, "/api/v1/genres/3", genreBody, http.StatusOK},
		{http.MethodDelete, "/api/v1/genres/3", "", http.StatusNoContent},
		{http.MethodPost, "/api/v1/halls", hallBody, http.StatusCreated},
		{http.MethodPut, "/api/v1/halls/4", hallEditBody, http.StatusOK},
		{http.MethodDelete, "/api/v1/halls/4", "", http.StatusNoContent},
		{http.MethodGet, "/api/v1/customers", "", http.StatusOK},
		{http.MethodGet, "/api/v1/customers/3", "", http.StatusOK},
		{http.MethodPut, "/api/v1/customers/3", customerBody, http.StatusOK},
		{http.MethodDelete, "/api/v1/customers/3", "", http.StatusNoContent},
	}
	for _, rt := range adminRoutes {
		t.Run(rt.method+" "+rt.target, func(t *testing.T) {
			fake := &fakeCatalog{}
			s := newCatalogServer(t, fake)

			assert.Equal(t, http.StatusUnauthorized, send(t, s, rt.method, rt.target, rt.body, "").Code, "без входа")
			assert.Equal(t, http.StatusForbidden, send(t, s, rt.method, rt.target, rt.body, customerToken).Code, "клиент")
			assert.False(t, fake.called, "без прав до сервиса запрос не доходит")

			for _, token := range []string{adminToken, rootToken} {
				rec := send(t, s, rt.method, rt.target, rt.body, token)
				assert.Equal(t, rt.status, rec.Code, rec.Body.String())
			}
			assert.True(t, fake.called)
		})
	}

	for _, target := range []string{
		"/api/v1/movies", "/api/v1/movies/42", "/api/v1/genres", "/api/v1/genres/3", "/api/v1/halls", "/api/v1/halls/4",
	} {
		t.Run("GET "+target+" без входа", func(t *testing.T) {
			rec := send(t, newCatalogServer(t, &fakeCatalog{}), http.MethodGet, target, "", "")
			assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		})
	}
}

func TestListMovies(t *testing.T) {
	t.Run("по умолчанию первые 20", func(t *testing.T) {
		fake := &fakeCatalog{}

		rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/movies", "", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, domain.ListQuery{Limit: 20}, fake.query)
		assert.JSONEq(t, `{
			"items": [{"id": 42, "title": "Дюна", "duration_min": 155, "age_rating": "12+", "release_year": 2021,
			           "genres": [{"id": 3, "name": "Фантастика"}]}],
			"total": 41, "limit": 20, "offset": 0
		}`, rec.Body.String())
	})

	t.Run("поиск и страница", func(t *testing.T) {
		fake := &fakeCatalog{}
		query := url.Values{"q": {"кот"}, "limit": {"5"}, "offset": {"10"}}

		rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/movies?"+query.Encode(), "", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.Equal(t, domain.ListQuery{Search: "кот", Limit: 5, Offset: 10}, fake.query)
	})

	t.Run("пустые поля", func(t *testing.T) {
		fake := &fakeCatalog{moviePg: domain.Page[domain.Movie]{
			Items: []domain.Movie{{ID: 1, Title: "Без жанра", DurationMin: 90, AgeRating: "0+"}},
			Total: 1,
		}}

		rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/movies", "", "")

		require.Equal(t, http.StatusOK, rec.Code)
		assert.JSONEq(t, `{
			"items": [{"id": 1, "title": "Без жанра", "duration_min": 90, "age_rating": "0+", "genres": []}],
			"total": 1, "limit": 20, "offset": 0
		}`, rec.Body.String(), "жанры — пустой массив, а не null")
	})
}

func TestListValidation(t *testing.T) {
	tests := []struct {
		query string
		want  map[string]string
	}{
		{"limit=0", map[string]string{"limit": "Не меньше 1"}},
		{"limit=101", map[string]string{"limit": "Не больше 100"}},
		{"offset=-1", map[string]string{"offset": "Не меньше 0"}},
		{"q=" + strings.Repeat("я", 101), map[string]string{"q": "Не длиннее 100 символов"}},
	}
	for _, tt := range tests {
		t.Run(tt.query[:min(len(tt.query), 12)], func(t *testing.T) {
			fake := &fakeCatalog{}

			rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/movies?"+tt.query, "", "")

			assertFields(t, rec, tt.want)
			assert.False(t, fake.called)
		})
	}

	t.Run("не число", func(t *testing.T) {
		rec := send(t, newCatalogServer(t, &fakeCatalog{}), http.MethodGet, "/api/v1/customers?limit=abc", "", adminToken)

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Equal(t, "bad_request", decodeJSON[errorBody](t, rec).Error.Code)
	})
}

func TestCreateMovie(t *testing.T) {
	fake := &fakeCatalog{}
	body := `{"title":"Дюна","duration_min":155,"age_rating":"12+","release_year":2021,
	          "description":"Пустыня.","poster_url":"https://example.com/poster.jpg","genre_ids":[3,4]}`

	rec := send(t, newCatalogServer(t, fake), http.MethodPost, "/api/v1/movies", body, adminToken)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "/api/v1/movies/42", rec.Header().Get(echo.HeaderLocation))
	assert.Equal(t, &domain.MovieInput{
		Title: "Дюна", DurationMin: 155, AgeRating: "12+", ReleaseYear: 2021,
		Description: "Пустыня.", PosterURL: "https://example.com/poster.jpg", GenreIDs: []int32{3, 4},
	}, fake.movie)
	assert.Equal(t, "Дюна", decodeJSON[movieResponse](t, rec).Title)
}

func TestMovieValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want map[string]string
	}{
		{
			name: "все поля неверные",
			body: `{"title":"   ","duration_min":0,"age_rating":"21+","release_year":1800,"genre_ids":[1,1]}`,
			want: map[string]string{
				"title":        "Обязательное поле",
				"duration_min": "Обязательное поле",
				"age_rating":   "Допустимые значения: 0+, 6+, 12+, 16+, 18+",
				"release_year": "Не меньше 1895",
				"genre_ids":    "Значения не должны повторяться",
			},
		},
		{
			name: "элемент списка",
			body: `{"title":"Дюна","duration_min":401,"age_rating":"12+","genre_ids":[3,0]}`,
			want: map[string]string{"duration_min": "Не больше 400", "genre_ids[1]": "Не меньше 1"},
		},
		{
			name: "длина в символах, а не в байтах",
			body: `{"title":"` + strings.Repeat("я", 201) + `","duration_min":90,"age_rating":"0+"}`,
			want: map[string]string{"title": "Не длиннее 200 символов"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeCatalog{}

			rec := send(t, newCatalogServer(t, fake), http.MethodPost, "/api/v1/movies", tt.body, adminToken)

			assertFields(t, rec, tt.want)
			assert.False(t, fake.called)
		})
	}

	t.Run("200 символов кириллицей проходят", func(t *testing.T) {
		body := `{"title":"` + strings.Repeat("я", 200) + `","duration_min":90,"age_rating":"0+"}`
		rec := send(t, newCatalogServer(t, &fakeCatalog{}), http.MethodPost, "/api/v1/movies", body, adminToken)
		assert.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	})
}

func TestBadID(t *testing.T) {
	for _, id := range []string{"abc", "0", "-1", "2147483648", "1.5"} {
		t.Run(id, func(t *testing.T) {
			fake := &fakeCatalog{}

			rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/movies/"+id, "", "")

			assert.Equal(t, http.StatusNotFound, rec.Code)
			assert.Equal(t, "not_found", decodeJSON[errorBody](t, rec).Error.Code)
			assert.False(t, fake.called, "в базу с таким id не идём")
		})
	}
}

func TestCatalogErrors(t *testing.T) {
	tests := []struct {
		name                 string
		method, target, body string
		err                  error
		status               int
		code                 string
	}{
		{"фильма нет", http.MethodGet, "/api/v1/movies/7", "", domain.ErrNotFound, http.StatusNotFound, "not_found"},
		{"у фильма есть сеансы", http.MethodDelete, "/api/v1/movies/42", "", domain.ErrHasDependents, http.StatusConflict, "has_dependents"},
		{"фильм стал длиннее и сеансы пересеклись", http.MethodPut, "/api/v1/movies/42", movieBody, domain.ErrSessionOverlap, http.StatusConflict, "session_overlap"},
		{"несуществующий жанр", http.MethodPost, "/api/v1/movies", movieBody, domain.ErrInvalidInput, http.StatusBadRequest, "invalid_input"},
		{"жанр уже есть", http.MethodPost, "/api/v1/genres", genreBody, domain.ErrAlreadyExists, http.StatusConflict, "already_exists"},
		{"email занят", http.MethodPut, "/api/v1/customers/3", customerBody, domain.ErrEmailTaken, http.StatusConflict, "email_taken"},
		{"удалить себя", http.MethodDelete, "/api/v1/customers/7", "", domain.ErrSelfAction, http.StatusForbidden, "self_action_forbidden"},
		{"удалить другого администратора", http.MethodDelete, "/api/v1/customers/8", "", domain.ErrRootOnly, http.StatusForbidden, "root_only"},
		{"понизить главного", http.MethodPut, "/api/v1/customers/1", customerBody, domain.ErrRootProtected, http.StatusForbidden, "root_protected"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := send(t, newCatalogServer(t, &fakeCatalog{err: tt.err}), tt.method, tt.target, tt.body, adminToken)

			assert.Equal(t, tt.status, rec.Code, rec.Body.String())
			assert.Equal(t, tt.code, decodeJSON[errorBody](t, rec).Error.Code)
		})
	}
}

func TestCreateHall(t *testing.T) {
	fake := &fakeCatalog{}

	rec := send(t, newCatalogServer(t, fake), http.MethodPost, "/api/v1/halls", hallBody, adminToken)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "/api/v1/halls/4", rec.Header().Get(echo.HeaderLocation))
	assert.Equal(t, &domain.HallInput{Name: "Зал 4", Type: domain.Hall3D}, fake.hall)
	assert.Equal(t, []domain.SeatRow{{Seats: 10, Type: domain.SeatStandard}, {Seats: 6, Type: domain.SeatVIP}}, fake.seatRows)
	assert.JSONEq(t, `{"id": 4, "name": "Зал 4", "hall_type": "3D", "seat_count": 16}`, rec.Body.String())
}

func TestHallValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want map[string]string
	}{
		{"без рядов", `{"name":"Зал 4","hall_type":"4D"}`, map[string]string{
			"hall_type": "Допустимые значения: 2D, 3D, IMAX",
			"rows":      "Обязательное поле",
		}},
		{"пустой список рядов", `{"name":"Зал 4","hall_type":"2D","rows":[]}`, map[string]string{
			"rows": "Элементов не меньше 1",
		}},
		{"ошибки внутри ряда", `{"name":"","hall_type":"2D","rows":[{"seats":0,"seat_type":"standard"},{"seats":5,"seat_type":"lux"}]}`, map[string]string{
			"name":              "Обязательное поле",
			"rows[0].seats":     "Обязательное поле",
			"rows[1].seat_type": "Допустимые значения: standard, vip, sofa",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeCatalog{}

			rec := send(t, newCatalogServer(t, fake), http.MethodPost, "/api/v1/halls", tt.body, adminToken)

			assertFields(t, rec, tt.want)
			assert.False(t, fake.called)
		})
	}
}

func TestUpdateCustomer(t *testing.T) {
	fake := &fakeCatalog{}
	body := `{"full_name":"Петров Пётр","email":"petrov@mail.ru","phone":"+79001112233","role":"admin"}`

	rec := send(t, newCatalogServer(t, fake), http.MethodPut, "/api/v1/customers/3", body, adminToken)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, int32(3), fake.id)
	assert.Equal(t, adminPrincipal, fake.actor, "сервис знает, кто меняет, и проверит права")
	assert.Equal(t, &domain.CustomerUpdate{
		FullName: "Петров Пётр", Email: "petrov@mail.ru", Phone: "+79001112233", Role: domain.RoleAdmin,
	}, fake.customer)
	assert.NotContains(t, rec.Body.String(), "password")
}

func TestCustomerValidation(t *testing.T) {
	body := `{"full_name":" ","email":"не email","phone":"89001112233","role":"owner"}`

	rec := send(t, newCatalogServer(t, &fakeCatalog{}), http.MethodPut, "/api/v1/customers/3", body, adminToken)

	assertFields(t, rec, map[string]string{
		"full_name": "Обязательное поле",
		"email":     "Некорректный email",
		"phone":     "Телефон в формате +79001234567",
		"role":      "Допустимые значения: customer, admin, root",
	})
}

func TestListCustomersHidesPasswordHash(t *testing.T) {
	fake := &fakeCatalog{}

	rec := send(t, newCatalogServer(t, fake), http.MethodGet, "/api/v1/customers?q=ivanov", "", adminToken)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, domain.ListQuery{Search: "ivanov", Limit: 20}, fake.query)
	assert.NotContains(t, rec.Body.String(), "password")
	assert.NotContains(t, rec.Body.String(), testCustomer.PasswordHash)
	assert.Contains(t, rec.Body.String(), `"total":1`)
}

func TestMoviePosterURL(t *testing.T) {
	for _, method := range []string{http.MethodPost, http.MethodPut} {
		path := "/api/v1/movies"
		if method == http.MethodPut {
			path += "/42"
		}
		t.Run(method, func(t *testing.T) {
			fake := &fakeCatalog{}
			body := `{"title":"Дюна","duration_min":155,"age_rating":"12+","poster_url":"javascript:alert(1)"}`
			rec := send(t, newCatalogServer(t, fake), method, path, body, adminToken)
			assert.Equal(t, http.StatusBadRequest, rec.Code)
			assert.False(t, fake.called)
		})
	}
	response := toMovieResponse(domain.Movie{PosterURL: "https://example.com/poster.jpg"})
	assert.Equal(t, "https://example.com/poster.jpg", response.PosterURL)
}
