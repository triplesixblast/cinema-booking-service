package redis

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestIdempotencyRecord(t *testing.T) {
	assert.Equal(t, "idem:5:key-1", idempotencyKey(5, "key-1"))

	t.Run("запрос выполняется", func(t *testing.T) {
		raw, err := json.Marshal(idempotencyValue{Fingerprint: "7:[1 3]"})
		require.NoError(t, err)
		assert.JSONEq(t, `{"fingerprint":"7:[1 3]"}`, string(raw), "ответа ещё нет")

		rec, err := decodeIdempotency(string(raw))
		require.NoError(t, err)
		assert.Equal(t, "7:[1 3]", rec.Fingerprint)
		assert.Empty(t, rec.Response)
	})

	t.Run("ответ сохранён", func(t *testing.T) {
		raw, err := json.Marshal(idempotencyValue{Fingerprint: "7:[1 3]", Response: json.RawMessage(`{"ID":42}`)})
		require.NoError(t, err)

		rec, err := decodeIdempotency(string(raw))
		require.NoError(t, err)
		assert.JSONEq(t, `{"ID":42}`, string(rec.Response))
	})

	_, err := decodeIdempotency("не json")
	assert.Error(t, err)
}
