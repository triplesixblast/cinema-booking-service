package worker

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEvery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		ctx, cancel := context.WithCancel(t.Context())
		start := time.Now()
		var runs, budgets []time.Duration
		done := make(chan struct{})
		go func() {
			defer close(done)
			Every(ctx, slog.New(slog.NewTextHandler(&logs, nil)), "test", time.Minute, func(ctx context.Context) error {
				deadline, _ := ctx.Deadline()
				runs = append(runs, time.Since(start))
				budgets = append(budgets, time.Until(deadline))
				return errors.New("boom")
			})
		}()

		time.Sleep(150 * time.Second)
		cancel()
		<-done

		assert.Equal(t, []time.Duration{0, time.Minute, 2 * time.Minute}, runs, "первый запуск сразу, дальше по интервалу")
		assert.Equal(t, []time.Duration{time.Minute, time.Minute, time.Minute}, budgets, "запуск не дольше интервала")
		assert.Equal(t, 3, strings.Count(logs.String(), "boom"), "ошибка не останавливает запуски")
	})
}

func TestEveryShutdownIsNotAnError(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var logs bytes.Buffer
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			Every(ctx, slog.New(slog.NewTextHandler(&logs, nil)), "test", time.Minute, func(ctx context.Context) error {
				<-ctx.Done()
				return ctx.Err()
			})
		}()

		synctest.Wait()
		cancel()
		<-done

		assert.Empty(t, logs.String())
	})
}
