package postgres

import (
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
)

// localTimestampCodec читает и пишет TIMESTAMP без зоны как время в поясе кинотеатра.
// стандартный кодек pgx считает такие значения временем UTC: сеанс в 19:00 по Москве
// приходит как 19:00 UTC, а при записи время из другого пояса не переводится
type localTimestampCodec struct {
	*pgtype.TimestampCodec
}

func (c localTimestampCodec) PlanEncode(m *pgtype.Map, oid uint32, format int16, value any) pgtype.EncodePlan {
	if _, ok := value.(pgtype.TimestampValuer); !ok {
		return nil
	}
	next := c.TimestampCodec.PlanEncode(m, oid, format, pgtype.Timestamp{})
	if next == nil {
		return nil
	}
	return encodeLocalTimestamp{loc: c.ScanLocation, next: next}
}

type encodeLocalTimestamp struct {
	loc  *time.Location
	next pgtype.EncodePlan
}

func (p encodeLocalTimestamp) Encode(value any, buf []byte) ([]byte, error) {
	valuer, ok := value.(pgtype.TimestampValuer)
	if !ok {
		return nil, fmt.Errorf("cannot encode %T as timestamp", value)
	}
	ts, err := valuer.TimestampValue()
	if err != nil {
		return nil, err
	}
	if ts.Valid && ts.InfinityModifier == pgtype.Finite {
		ts.Time = ts.Time.In(p.loc)
	}
	return p.next.Encode(ts, buf)
}

// registerTimeCodecs настраивает соединение так, чтобы всё время из базы приходило в поясе loc
func registerTimeCodecs(m *pgtype.Map, loc *time.Location) {
	m.RegisterType(&pgtype.Type{
		Name:  "timestamp",
		OID:   pgtype.TimestampOID,
		Codec: localTimestampCodec{&pgtype.TimestampCodec{ScanLocation: loc}},
	})
	m.RegisterType(&pgtype.Type{
		Name:  "timestamptz",
		OID:   pgtype.TimestamptzOID,
		Codec: &pgtype.TimestamptzCodec{ScanLocation: loc},
	})
}
