//go:build integration

package integration

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/domain"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
)

func TestSessionOverlap(t *testing.T) {
	sessions := postgres.NewSessions(db)
	// следующий сеанс в зале можно начать после фильма и 15 минут уборки
	const slot = (movieDuration + 15) * time.Minute
	start := time.Now().Add(48 * time.Hour).Truncate(time.Hour)

	t.Run("границы", func(t *testing.T) {
		ctx := t.Context()
		hall := newHall(t, 1)
		_, err := sessions.Create(ctx, sessionInput(hall, start))
		require.NoError(t, err)

		for _, at := range []time.Time{start, start.Add(slot - time.Minute), start.Add(-slot + time.Minute)} {
			_, err := sessions.Create(ctx, sessionInput(hall, at))
			require.ErrorIs(t, err, domain.ErrSessionOverlap, "%s", at)
		}

		next, err := sessions.Create(ctx, sessionInput(hall, start.Add(slot)))
		require.NoError(t, err, "сразу после уборки")
		_, err = sessions.Create(ctx, sessionInput(hall, start.Add(-slot)))
		require.NoError(t, err, "уборка кончается к началу")
		_, err = sessions.Create(ctx, sessionInput(newHall(t, 1), start))
		require.NoError(t, err, "в другом зале то же время свободно")

		_, err = sessions.Update(ctx, next.ID, sessionInput(hall, start.Add(time.Hour)))
		require.ErrorIs(t, err, domain.ErrSessionOverlap, "перенос на занятое время")
	})

	t.Run("одновременное создание", func(t *testing.T) {
		ctx := t.Context()
		hall := newHall(t, 1)
		inserted, done := make(chan struct{}), make(chan struct{})

		var firstErr error
		var wg sync.WaitGroup
		wg.Go(func() {
			firstErr = db.WithTx(ctx, func(ctx context.Context) error {
				_, err := sessions.Create(ctx, sessionInput(hall, start))
				close(inserted)
				// первый сеанс ещё не закоммичен: второй либо проскочит сейчас, либо встанет в очередь
				select {
				case <-done:
				case <-time.After(500 * time.Millisecond):
				}
				return err
			})
		})
		<-inserted
		_, secondErr := sessions.Create(ctx, sessionInput(hall, start.Add(time.Hour)))
		close(done)
		wg.Wait()

		require.NoError(t, firstErr)
		require.ErrorIs(t, secondErr, domain.ErrSessionOverlap)
	})
}
