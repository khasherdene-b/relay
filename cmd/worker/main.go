// Command worker receives queued jobs and applies each one exactly once. It
// also sends receipt webhooks and runs housekeeping (retention and gauges).
package main

import (
	"context"
	"flag"
	"os"

	"github.com/khasherdene-b/relay/internal/housekeeping"
	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/platform/bootstrap"
	"github.com/khasherdene-b/relay/internal/platform/opsserver"
	"github.com/khasherdene-b/relay/internal/platform/queue"
	"github.com/khasherdene-b/relay/internal/webhooks"
	"github.com/khasherdene-b/relay/internal/worker"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe this service's ops port and exit")
	flag.Parse()
	if *healthcheck {
		os.Exit(opsserver.Healthcheck("RELAY_OPS_ADDR", ":9090"))
	}
	bootstrap.Main("relay-worker", run)
}

func run(ctx context.Context, app bootstrap.App) error {
	cfg := app.Config
	if err := cfg.RequireQueue(); err != nil {
		return err
	}
	awsCfg, err := queue.LoadAWSConfig(ctx)
	if err != nil {
		return err
	}
	jobQueue, err := queue.NewSQS(awsCfg, cfg.Queue.URL, cfg.Queue.WaitSeconds)
	if err != nil {
		return err
	}
	watched := map[string]queue.Queue{"jobs": jobQueue}
	if cfg.Queue.DLQURL != "" {
		if watched["dlq"], err = queue.NewSQS(awsCfg, cfg.Queue.DLQURL, 0); err != nil {
			return err
		}
	}

	opsserver.Start(ctx, cfg.HTTP.OpsAddr, app.Pool.Ping, app.Log)
	go housekeeping.New(app.Pool, watched, housekeeping.Retention{
		Outbox: cfg.Retention.Outbox, Deliveries: cfg.Retention.Deliveries,
	}, app.Log).Run(ctx, cfg.Retention.Interval)

	var opts []jobs.Option
	if cfg.ReceiptsEnabled() {
		opts = append(opts, jobs.WithReceipts())
		go webhooks.NewDispatcher(app.Pool, webhooks.Config{
			URL: cfg.Webhook.URL, Secret: cfg.Webhook.Secret, MaxAttempts: cfg.Webhook.MaxAttempts,
			Timeout: cfg.Webhook.Timeout, Concurrency: cfg.Webhook.Concurrency,
			Faults: cfg.HTTP.AllowFaultInjection,
		}, app.Log).Run(ctx, cfg.Outbox.PublishInterval)
	}

	app.Log.Info("polling", "queue", cfg.Queue.URL, "concurrency", cfg.Worker.Concurrency,
		"receipts", cfg.ReceiptsEnabled())
	worker.New(jobQueue, jobs.NewStore(app.Pool, opts...), app.Log,
		cfg.Worker.Concurrency, cfg.Queue.VisibilityTimeout).Run(ctx)
	return nil
}
