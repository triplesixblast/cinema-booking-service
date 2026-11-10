package postgres

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLocalTimestampCodec(t *testing.T) {
	moscow, err := time.LoadLocation("Europe/Moscow")
	require.NoError(t, err)
	m := pgtype.NewMap()
	registerTimeCodecs(m, moscow)

	// один и тот же момент, записанный в разных поясах
	inputs := map[string]time.Time{
		"moscow":     time.Date(2026, 11, 10, 19, 0, 0, 0, moscow),
		"utc":        time.Date(2026, 11, 10, 16, 0, 0, 0, time.UTC),
		"fixed zone": time.Date(2026, 11, 10, 21, 0, 0, 0, time.FixedZone("", 5*3600)),
	}
	formats := map[string]int16{"text": pgtype.TextFormatCode, "binary": pgtype.BinaryFormatCode}

	for inputName, in := range inputs {
		for formatName, format := range formats {
			t.Run(inputName+"/"+formatName, func(t *testing.T) {
				buf, err := m.Encode(pgtype.TimestampOID, format, in, nil)
				require.NoError(t, err)
				if format == pgtype.TextFormatCode {
					assert.Equal(t, "2026-11-10 19:00:00", string(buf), "в базу уходит московское время")
				}

				var out time.Time
				require.NoError(t, m.Scan(pgtype.TimestampOID, format, buf, &out))
				assert.True(t, in.Equal(out), "момент времени не изменился: %s", out)
				assert.Equal(t, moscow, out.Location())
				assert.Equal(t, 19, out.Hour())
			})
		}
	}
}

func TestLocalTimestampCodecNull(t *testing.T) {
	moscow, err := time.LoadLocation("Europe/Moscow")
	require.NoError(t, err)
	m := pgtype.NewMap()
	registerTimeCodecs(m, moscow)

	var null *time.Time
	buf, err := m.Encode(pgtype.TimestampOID, pgtype.BinaryFormatCode, null, nil)
	require.NoError(t, err)
	assert.Nil(t, buf)

	out := &time.Time{}
	require.NoError(t, m.Scan(pgtype.TimestampOID, pgtype.BinaryFormatCode, nil, &out))
	assert.Nil(t, out)
}

func TestTimestamptzScansIntoLocation(t *testing.T) {
	moscow, err := time.LoadLocation("Europe/Moscow")
	require.NoError(t, err)
	m := pgtype.NewMap()
	registerTimeCodecs(m, moscow)

	in := time.Date(2026, 11, 10, 16, 0, 0, 0, time.UTC)
	buf, err := m.Encode(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, in, nil)
	require.NoError(t, err)

	var out time.Time
	require.NoError(t, m.Scan(pgtype.TimestamptzOID, pgtype.BinaryFormatCode, buf, &out))
	assert.True(t, in.Equal(out))
	assert.Equal(t, moscow, out.Location())
}
