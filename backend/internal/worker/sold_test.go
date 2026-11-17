package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var errRedisDown = errors.New("redis: connection refused")

type fakeDB struct {
	upcoming []int32
}

func (f fakeDB) UpcomingIDs(context.Context) ([]int32, error) {
	return f.upcoming, nil
}

func (fakeDB) SoldSeatIDs(_ context.Context, sessionID int32) ([]int32, error) {
	return []int32{sessionID * 10}, nil
}

type fakeCache struct {
	fixed  map[int32]bool
	errs   map[int32]error
	loaded map[int32][]int32
}

func (f *fakeCache) Reconcile(ctx context.Context, sessionID int32, load func(context.Context) ([]int32, error)) (bool, error) {
	if err := f.errs[sessionID]; err != nil {
		return false, err
	}
	seats, err := load(ctx)
	if err != nil {
		return false, err
	}
	f.loaded[sessionID] = seats
	return f.fixed[sessionID], nil
}

func TestSoldSync(t *testing.T) {
	var logs bytes.Buffer
	cache := &fakeCache{
		fixed:  map[int32]bool{3: true},
		errs:   map[int32]error{2: errRedisDown},
		loaded: map[int32][]int32{},
	}
	db := fakeDB{upcoming: []int32{1, 2, 3}}
	sync := NewSoldSync(db, db, cache, slog.New(slog.NewTextHandler(&logs, nil)))

	err := sync.Run(t.Context())

	require.ErrorIs(t, err, errRedisDown)
	require.ErrorContains(t, err, "1 of 3")
	assert.Equal(t, map[int32][]int32{1: {10}, 3: {30}}, cache.loaded, "ошибка на одном сеансе не мешает остальным")
	assert.Contains(t, logs.String(), "session_id=3")
	assert.NotContains(t, logs.String(), "session_id=1")
}
