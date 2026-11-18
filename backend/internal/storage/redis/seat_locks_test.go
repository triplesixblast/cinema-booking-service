package redis

import (
	"path"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/scripts"
)

func TestScriptsBuildSameKeys(t *testing.T) {
	assert.Equal(t, "seat_lock:4:12", seatLockKey(4, 12))
	for name, src := range map[string]string{"lock": scripts.LockSeats(), "release": scripts.ReleaseSeats()} {
		assert.Contains(t, src, "'"+seatLockPrefix+"' .. ", name)
		assert.Contains(t, src, `'`+cartSessionField+`'`, name)
	}
}

func TestParseLockReply(t *testing.T) {
	t.Run("места заняты", func(t *testing.T) {
		out, err := parseLockReply([]any{int64(0), []any{"12", "14"}})

		require.NoError(t, err)
		assert.Equal(t, domain.LockOutcome{Taken: []int32{12, 14}}, out)
	})

	t.Run("места за клиентом", func(t *testing.T) {
		out, err := parseLockReply([]any{int64(1), "3", []any{"7"}, []any{"12", "14"}})

		require.NoError(t, err)
		assert.Equal(t, domain.LockOutcome{ReleasedSession: 3, Released: []int32{7}, Locked: []int32{12, 14}}, out)
	})

	t.Run("корзины не было", func(t *testing.T) {
		out, err := parseLockReply([]any{int64(1), "0", []any{}, []any{"12"}})

		require.NoError(t, err)
		assert.Zero(t, out.ReleasedSession)
		assert.Empty(t, out.Released)
	})

	for _, reply := range [][]any{
		nil,
		{int64(2)},
		{int64(1), "3", []any{"7"}},
		{int64(0), []any{"двенадцать"}},
		{"1", "3", []any{}, []any{}},
	} {
		_, err := parseLockReply(reply)
		assert.Error(t, err, "%v", reply)
	}
}

func TestDecodeCart(t *testing.T) {
	cart, err := decodeCart(map[string]string{"session": "4", "14": "550.00", "12": "330.50"})

	require.NoError(t, err)
	assert.Equal(t, int32(4), cart.SessionID)
	require.Len(t, cart.Seats, 2)
	assert.Equal(t, int32(12), cart.Seats[0].SeatID, "места по порядку")
	assert.Equal(t, "330.5", cart.Seats[0].Price.String())
	assert.Equal(t, "880.5", cart.Total().String())

	_, err = decodeCart(map[string]string{"12": "дорого", "место": "1"})
	require.Error(t, err)
	for _, part := range []string{"session", "price of seat 12", `seat "место"`} {
		assert.ErrorContains(t, err, part)
	}
}

func TestParseOwner(t *testing.T) {
	id, err := parseOwner("customer:42")
	require.NoError(t, err)
	assert.Equal(t, int32(42), id)
	assert.Equal(t, "customer:42", lockOwner(42))

	for _, owner := range []string{"42", "admin:1", "customer:", "customer:x"} {
		_, err := parseOwner(owner)
		assert.Error(t, err, owner)
	}
}

func TestDecodeSold(t *testing.T) {
	ids, err := decodeSold([]string{soldSentinel, "5", "3"})
	require.NoError(t, err)
	assert.ElementsMatch(t, []int32{5, 3}, ids)

	ids, err = decodeSold([]string{soldSentinel})
	require.NoError(t, err)
	assert.Empty(t, ids, "служебный элемент — не место")

	_, err = decodeSold([]string{"5", "пять"})
	assert.Error(t, err)
}

func TestEncodeSeatEvent(t *testing.T) {
	payload, err := encodeSeatEvent(domain.SeatEvent{Type: domain.EventSeatLocked, SessionID: 4, SeatIDs: []int32{12, 14}})

	require.NoError(t, err)
	assert.JSONEq(t, `{"type":"seat_locked","session_id":4,"seat_ids":[12,14]}`, string(payload))
	assert.Equal(t, "session:4:events", sessionEventsChannel(4))
}

func TestDecodeSeatEvent(t *testing.T) {
	want := domain.SeatEvent{Type: domain.EventSeatSold, SessionID: 4, SeatIDs: []int32{12, 14}}
	payload, err := encodeSeatEvent(want)
	require.NoError(t, err)

	got, err := decodeSeatEvent(string(payload))
	require.NoError(t, err)
	assert.Equal(t, want, got)

	matched, err := path.Match(seatEventsPattern, sessionEventsChannel(4))
	require.NoError(t, err)
	assert.True(t, matched, "подписка не услышит канал публикации")

	for _, bad := range []string{
		`не json`,
		`{"type":"seat_stolen","session_id":4,"seat_ids":[12]}`,
		`{"type":"seat_locked","seat_ids":[12]}`,
	} {
		_, err := decodeSeatEvent(bad)
		assert.Error(t, err, bad)
	}
}
