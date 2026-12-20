// Package bootstrap is the startup every long-running Relay binary shares:
// JSON logs, config, signal handling, tracing and the database pool.
package bootstrap

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/khasherdene-b/relay/internal/platform/config"
	"github.com/khasherdene-b/relay/internal/platform/database"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

// App is what a service's run function receives.
type App struct {
	Config config.Config
	Log    *slog.Logger
	Pool   *pgxpool.Pool
}

// Main starts service and exits non-zero if run returns an error. The context
// passed to run is cancelled on SIGINT or SIGTERM.
func Main(service string, run func(ctx context.Context, app App) error) {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil)).With("service", service)
	if err := start(service, log, run); err != nil {
		log.Error("exit", "err", err)
		os.Exit(1)
	}
	log.Info("stopped")
}

func start(service string, log *slog.Logger, run func(context.Context, App) error) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	shutdownTracing, err := telemetry.Setup(ctx, service)
	if err != nil {
		return err
	}
	defer func() {
		flush, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTracing(flush)
	}()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	log.Info("starting", "env", cfg.Env)
	return run(ctx, App{Config: cfg, Log: log, Pool: pool})
}
