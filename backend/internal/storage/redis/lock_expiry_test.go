package redis

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParseSeatLockKey(t *testing.T) {
	sessionID, seatID, ok := parseSeatLockKey(seatLockKey(4, 12))

	require.True(t, ok)
	assert.Equal(t, int32(4), sessionID)
	assert.Equal(t, int32(12), seatID)

	for _, key := range []string{
		cartKey(4),
		soldKey(4),
		lockExpiredKey(4, 12),
		"seat_lock:4",
		"seat_lock:4:12:1",
		"seat_lock:4:x",
		"seat_lock::12",
		"seat_lock:0:12",
		"seat_lock:-4:12",
	} {
		_, _, ok := parseSeatLockKey(key)
		assert.False(t, ok, key)
	}
}

func TestWithExpiredEvents(t *testing.T) {
	for flags, want := range map[string]string{
		"":    "Ex",
		"Ex":  "Ex",
		"xE":  "xE",
		"E":   "Ex",
		"Kx":  "KxE",
		"Kg":  "KgEx",
		"AKE": "AKE",
	} {
		assert.Equal(t, want, withExpiredEvents(flags), "флаги %q", flags)
	}
}
