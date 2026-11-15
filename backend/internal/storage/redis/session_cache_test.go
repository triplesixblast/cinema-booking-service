package redis

import (
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
)

func TestSessionRoundTrip(t *testing.T) {
	moscow, err := time.LoadLocation("Europe/Moscow")
	require.NoError(t, err)
	s := domain.Session{
		ID:        4,
		StartsAt:  time.Date(2026, 11, 13, 10, 0, 0, 0, moscow),
		BasePrice: decimal.RequireFromString("350.50"),
		Movie:     domain.SessionMovie{ID: 2, Title: "Кот в большом городе", DurationMin: 95, AgeRating: "0+"},
		Hall:      domain.SessionHall{ID: 1, Name: "Зал 1", Type: domain.Hall2D},
	}

	fields := encodeSession(s)
	got, err := decodeSession(4, fields, moscow)

	require.NoError(t, err)
	assert.Equal(t, "2026-11-13T10:00:00+03:00", fields["starts_at"])
	assert.True(t, got.BasePrice.Equal(s.BasePrice))
	got.BasePrice = s.BasePrice
	assert.Equal(t, s, got, "время возвращается в поясе кинотеатра")
}

func TestDecodeBrokenSession(t *testing.T) {
	_, err := decodeSession(4, map[string]string{"title": "Кот", "starts_at": "вчера"}, time.UTC)

	require.Error(t, err)
	for _, field := range []string{"starts_at", "base_price", "movie_id", "hall", "hall_type"} {
		assert.ErrorContains(t, err, field)
	}
}
