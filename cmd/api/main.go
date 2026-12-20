// Command api serves the public HTTP API (and the console, when enabled)
// and runs the outbox publisher that moves committed jobs onto the queue.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/khasherdene-b/relay/internal/httpapi"
	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/outbox"
	"github.com/khasherdene-b/relay/internal/platform/bootstrap"
	"github.com/khasherdene-b/relay/internal/platform/opsserver"
	"github.com/khasherdene-b/relay/internal/platform/queue"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "probe this service's ops port and exit")
	flag.Parse()
	if *healthcheck {
		os.Exit(opsserver.Healthcheck("RELAY_OPS_ADDR", ":9090"))
	}
	bootstrap.Main("relay-api", run)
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

	opsserver.Start(ctx, cfg.HTTP.OpsAddr, app.Pool.Ping, app.Log)
	go outbox.NewPublisher(app.Pool, jobQueue, app.Log).Run(ctx, cfg.Outbox.PublishInterval)

	handler := httpapi.New(httpapi.Options{ //nolint:contextcheck // gin handlers take their context from each request
		Store:               jobs.NewStore(app.Pool),
		Log:                 app.Log,
		APIKeyHashes:        cfg.HTTP.APIKeyHashes,
		RateLimit:           cfg.HTTP.RateLimit,
		RateBurst:           cfg.HTTP.RateBurst,
		Console:             cfg.HTTP.Console,
		AllowFaultInjection: cfg.HTTP.AllowFaultInjection,
		TraceURL:            cfg.HTTP.TraceURL,
	})
	if len(cfg.HTTP.APIKeyHashes) == 0 {
		app.Log.Warn("no API keys configured: /v1 is open (development only)")
	}
	return serve(ctx, &http.Server{
		Addr:              cfg.HTTP.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}, app)
}

// serve runs srv until ctx is cancelled, then drains in-flight requests.
func serve(ctx context.Context, srv *http.Server, app bootstrap.App) error {
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	app.Log.Info("listening", "addr", srv.Addr, "ops", app.Config.HTTP.OpsAddr)

	select {
	case err := <-errc:
		return fmt.Errorf("listen: %w", err)
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
