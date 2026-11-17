package worker

import (
	"context"
	"log/slog"
	"time"
)

// Every запускает job сразу и дальше раз в interval, пока не отменён ctx.
// ошибка только пишется в лог, следующий запуск попробует снова
func Every(ctx context.Context, log *slog.Logger, name string, interval time.Duration, job func(context.Context) error) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		run(ctx, log, name, interval, job)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// запуск длится не дольше интервала, чтобы не наложиться на следующий
func run(parent context.Context, log *slog.Logger, name string, timeout time.Duration, job func(context.Context) error) {
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	start := time.Now()
	err := job(ctx)
	switch {
	case parent.Err() != nil:
		// сервер останавливается, прерванный запуск — не ошибка
	case err != nil:
		log.WarnContext(ctx, "background job failed", slog.String("job", name), slog.Any("error", err))
	default:
		log.DebugContext(ctx, "background job done",
			slog.String("job", name), slog.Float64("duration_ms", float64(time.Since(start).Microseconds())/1000))
	}
}
