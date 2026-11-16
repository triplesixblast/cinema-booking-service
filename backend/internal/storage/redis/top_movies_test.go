package redis

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestTopMoviesKey(t *testing.T) {
	msk := time.FixedZone("MSK", 3*3600)
	night := time.Date(2026, 11, 12, 22, 30, 0, 0, time.UTC)

	assert.Equal(t, "top:movies:2026-11-13", topMoviesKey(night.In(msk)), "день берётся в поясе переданного времени")
	assert.Equal(t, "top:movies:2026-11-12", topMoviesKey(night))
}
