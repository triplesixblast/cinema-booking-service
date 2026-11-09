package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"text/tabwriter"
	"time"

	_ "time/tzdata"

	"github.com/triplesixblast/cinema-booking-service/backend/internal/config"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/logging"
	"github.com/triplesixblast/cinema-booking-service/backend/internal/storage/postgres"
)

const (
	usage          = "usage: migrate <up|down|status|seed>"
	connectTimeout = 10 * time.Second
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintf(os.Stderr, "migrate: %v\n", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New(usage)
	}
	command := args[0]
	switch command {
	case "up", "down", "status", "seed":
	default:
		return fmt.Errorf("unknown command %q, %s", command, usage)
	}

	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stderr, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, postgres.PoolOptions{
		DSN:            cfg.Postgres.DSN,
		MaxConns:       2,
		TimeZone:       cfg.TimeZone,
		ConnectTimeout: connectTimeout,
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	if command == "seed" {
		return postgres.Seed(ctx, pool, log)
	}

	migrator, err := postgres.NewMigrator(pool, log)
	if err != nil {
		return err
	}
	defer migrator.Close()

	switch command {
	case "up":
		return migrator.Up(ctx)
	case "down":
		return migrator.Down(ctx)
	default:
		return printStatus(ctx, migrator)
	}
}

func printStatus(ctx context.Context, m *postgres.Migrator) error {
	statuses, err := m.Status(ctx)
	if err != nil {
		return err
	}
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "VERSION\tSTATE\tAPPLIED AT\tFILE")
	for _, s := range statuses {
		state, appliedAt := "pending", "-"
		if s.Applied {
			state, appliedAt = "applied", s.AppliedAt.Format(time.DateTime)
		}
		fmt.Fprintf(w, "%05d\t%s\t%s\t%s\n", s.Version, state, appliedAt, s.File)
	}
	return w.Flush()
}
