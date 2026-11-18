package httpapi

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
)

var (
	msk         = time.FixedZone("MSK", 3*3600)
	testSession = domain.Session{
		ID:        4,
		StartsAt:  time.Date(2026, 11, 13, 10, 0, 0, 0, msk),
		BasePrice: decimal.RequireFromString("350"),
		Movie:     domain.SessionMovie{ID: 2, Title: "Кот в большом городе", DurationMin: 95, AgeRating: "0+"},
		Hall:      domain.SessionHall{ID: 1, Name: "Зал 1", Type: domain.Hall2D},
	}
)

type fakeSessionService struct {
	err    error
	called bool
	id     int32
	query  domain.SessionQuery
	input  *domain.SessionInput
}

func (f *fakeSessionService) Sessions(_ context.Context, q domain.SessionQuery) ([]domain.AfishaSession, error) {
	f.called, f.query = true, q
	return []domain.AfishaSession{{Session: testSession, FreeSeats: 93}}, f.err
}

func (f *fakeSessionService) Session(_ context.Context, id int32) (domain.Session, error) {
	f.called, f.id = true, id
	return testSession, f.err
}

func (f *fakeSessionService) CreateSession(_ context.Context, in domain.SessionInput) (domain.Session, error) {
	f.called, f.input = true, &in
	return testSession, f.err
}

func (f *fakeSessionService) UpdateSession(_ context.Context, id int32, in domain.SessionInput) (domain.Session, error) {
	f.called, f.id, f.input = true, id, &in
	return testSession, f.err
}

func (f *fakeSessionService) DeleteSession(_ context.Context, id int32) error {
	f.called, f.id = true, id
	return f.err
}

func newSessionServer(t *testing.T, fake *fakeSessionService) *Server {
	t.Helper()
	return NewServer(testConfig(), logging.New(&bytes.Buffer{}, slog.LevelDebug),
		Deps{Auth: tokenAuth{}, Sessions: fake})
}

// сеанс через месяц: валидатор требует время в будущем
func futureSessionBody() string {
	starts := time.Now().In(msk).AddDate(0, 1, 0).Truncate(time.Hour).Format(time.RFC3339)
	return `{"movie_id":2,"hall_id":1,"starts_at":"` + starts + `","base_price":"350.50"}`
}

func TestSessionAccess(t *testing.T) {
	writes := []struct {
		method, target string
		status         int
	}{
		{http.MethodPost, "/api/v1/sessions", http.StatusCreated},
		{http.MethodPut, "/api/v1/sessions/4", http.StatusOK},
		{http.MethodDelete, "/api/v1/sessions/4", http.StatusNoContent},
	}
	for _, w := range writes {
		t.Run(w.method, func(t *testing.T) {
			fake := &fakeSessionService{}
			s := newSessionServer(t, fake)
			body := ""
			if w.method != http.MethodDelete {
				body = futureSessionBody()
			}

			assert.Equal(t, http.StatusUnauthorized, send(t, s, w.method, w.target, body, "").Code)
			assert.Equal(t, http.StatusForbidden, send(t, s, w.method, w.target, body, customerToken).Code)
			assert.False(t, fake.called)
			rec := send(t, s, w.method, w.target, body, adminToken)
			assert.Equal(t, w.status, rec.Code, rec.Body.String())
		})
	}

	for _, target := range []string{"/api/v1/sessions", "/api/v1/sessions/4"} {
		rec := send(t, newSessionServer(t, &fakeSessionService{}), http.MethodGet, target, "", "")
		assert.Equal(t, http.StatusOK, rec.Code, target)
	}
}

func TestAfisha(t *testing.T) {
	fake := &fakeSessionService{}

	rec := send(t, newSessionServer(t, fake), http.MethodGet, "/api/v1/sessions?date=2026-11-13&movie_id=2", "", "")

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, int32(2), fake.query.MovieID)
	y, m, d := fake.query.Day.Date()
	assert.Equal(t, []int{2026, 11, 13}, []int{y, int(m), d})
	assert.JSONEq(t, `{"items": [{
		"id": 4,
		"starts_at": "2026-11-13T10:00:00+03:00",
		"ends_at": "2026-11-13T11:35:00+03:00",
		"base_price": "350.00",
		"free_seats": 93,
		"movie": {"id": 2, "title": "Кот в большом городе", "duration_min": 95, "age_rating": "0+"},
		"hall": {"id": 1, "name": "Зал 1", "hall_type": "2D"}
	}]}`, rec.Body.String())
}

func TestAfishaWithoutFilters(t *testing.T) {
	fake := &fakeSessionService{}

	rec := send(t, newSessionServer(t, fake), http.MethodGet, "/api/v1/sessions", "", "")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, domain.SessionQuery{}, fake.query, "без даты сервис отдаёт неделю")
}

func TestAfishaValidation(t *testing.T) {
	tests := []struct {
		query string
		want  map[string]string
	}{
		{"date=13.11.2026", map[string]string{"date": "Дата в формате ГГГГ-ММ-ДД"}},
		{"date=2026-02-30", map[string]string{"date": "Дата в формате ГГГГ-ММ-ДД"}},
		{"movie_id=-1", map[string]string{"movie_id": "Не меньше 1"}},
	}
	for _, tt := range tests {
		t.Run(tt.query, func(t *testing.T) {
			fake := &fakeSessionService{}

			rec := send(t, newSessionServer(t, fake), http.MethodGet, "/api/v1/sessions?"+tt.query, "", "")

			assertFields(t, rec, tt.want)
			assert.False(t, fake.called)
		})
	}
}

func TestSessionCard(t *testing.T) {
	fake := &fakeSessionService{}

	rec := send(t, newSessionServer(t, fake), http.MethodGet, "/api/v1/sessions/4", "", "")

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, int32(4), fake.id)
	assert.NotContains(t, rec.Body.String(), "free_seats", "карточка кэшируется на час, свободные места в ней устарели бы")
}

func TestCreateSession(t *testing.T) {
	fake := &fakeSessionService{}
	body := `{"movie_id":2,"hall_id":1,"starts_at":"2099-01-10T19:00:00+03:00","base_price":350.5}`

	rec := send(t, newSessionServer(t, fake), http.MethodPost, "/api/v1/sessions", body, adminToken)

	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "/api/v1/sessions/4", rec.Header().Get(echo.HeaderLocation))
	require.NotNil(t, fake.input)
	assert.Equal(t, int32(2), fake.input.MovieID)
	assert.Equal(t, int32(1), fake.input.HallID)
	assert.True(t, fake.input.StartsAt.Equal(time.Date(2099, 1, 10, 16, 0, 0, 0, time.UTC)), "смещение из запроса учтено")
	assert.True(t, fake.input.BasePrice.Equal(decimal.RequireFromString("350.50")), "цену можно передать числом")
}

func TestSessionValidation(t *testing.T) {
	tests := []struct {
		name string
		body string
		want map[string]string
	}{
		{
			name: "пустой запрос",
			body: `{}`,
			want: map[string]string{
				"movie_id":   "Обязательное поле",
				"hall_id":    "Обязательное поле",
				"starts_at":  "Обязательное поле",
				"base_price": "Больше нуля",
			},
		},
		{
			name: "сеанс в прошлом",
			body: `{"movie_id":2,"hall_id":1,"starts_at":"2020-01-01T10:00:00+03:00","base_price":"350"}`,
			want: map[string]string{"starts_at": "Время должно быть в будущем"},
		},
		{
			name: "копейки",
			body: `{"movie_id":2,"hall_id":1,"starts_at":"2099-01-01T10:00:00+03:00","base_price":"350.555"}`,
			want: map[string]string{"base_price": "Не больше двух знаков после запятой"},
		},
		{
			name: "слишком дорого",
			body: `{"movie_id":2,"hall_id":1,"starts_at":"2099-01-01T10:00:00+03:00","base_price":"1000000"}`,
			want: map[string]string{"base_price": "Не больше 999999.99"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fake := &fakeSessionService{}

			rec := send(t, newSessionServer(t, fake), http.MethodPost, "/api/v1/sessions", tt.body, adminToken)

			assertFields(t, rec, tt.want)
			assert.False(t, fake.called)
		})
	}

	t.Run("время без смещения", func(t *testing.T) {
		body := `{"movie_id":2,"hall_id":1,"starts_at":"2099-01-01T10:00:00","base_price":"350"}`
		rec := send(t, newSessionServer(t, &fakeSessionService{}), http.MethodPost, "/api/v1/sessions", body, adminToken)
		assert.Equal(t, http.StatusBadRequest, rec.Code)
	})
}

func TestSessionErrors(t *testing.T) {
	tests := []struct {
		name           string
		method, target string
		err            error
		status         int
		code           string
	}{
		{"сеанса нет", http.MethodGet, "/api/v1/sessions/99", domain.ErrNotFound, http.StatusNotFound, "not_found"},
		{"пересечение в зале", http.MethodPost, "/api/v1/sessions", domain.ErrSessionOverlap, http.StatusConflict, "session_overlap"},
		{"фильма или зала нет", http.MethodPost, "/api/v1/sessions", domain.ErrInvalidInput, http.StatusBadRequest, "invalid_input"},
		{"проданы билеты", http.MethodPut, "/api/v1/sessions/4", domain.ErrSessionHasTickets, http.StatusConflict, "session_has_tickets"},
		{"удалить с билетами", http.MethodDelete, "/api/v1/sessions/4", domain.ErrHasDependents, http.StatusConflict, "has_dependents"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := ""
			if tt.method == http.MethodPost || tt.method == http.MethodPut {
				body = futureSessionBody()
			}

			rec := send(t, newSessionServer(t, &fakeSessionService{err: tt.err}), tt.method, tt.target, body, adminToken)

			assert.Equal(t, tt.status, rec.Code, rec.Body.String())
			assert.Equal(t, tt.code, decodeJSON[errorBody](t, rec).Error.Code)
		})
	}
}
