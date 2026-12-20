package webhooks

import (
	"context"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"golang.org/x/sync/errgroup"
	"golang.org/x/sync/semaphore"

	"github.com/khasherdene-b/relay/internal/platform/database/dbgen"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

type Config struct {
	URL         string
	Secret      string
	MaxAttempts int
	Timeout     time.Duration
	// Concurrency is how many receipts are in flight at once. One slow
	// customer response must not hold up every other receipt.
	Concurrency int
	// Faults forwards simulate_lost_ack to the receiver as HeaderTestFault.
	Faults bool
}

// Dispatcher leases due receipts from PostgreSQL and POSTs them.
type Dispatcher struct {
	q      *dbgen.Queries
	client *http.Client
	cfg    Config
	log    *slog.Logger
}

func NewDispatcher(pool *pgxpool.Pool, cfg Config, log *slog.Logger) *Dispatcher {
	return &Dispatcher{
		q:      dbgen.New(pool),
		client: &http.Client{Timeout: cfg.Timeout, Transport: otelhttp.NewTransport(http.DefaultTransport)},
		cfg:    cfg,
		log:    log,
	}
}

// DispatchOnce leases up to Concurrency x 4 due receipts, sends them with
// up to Concurrency in flight, and returns how many it tried.
func (d *Dispatcher) DispatchOnce(ctx context.Context) (int, error) {
	limit := max(d.cfg.Concurrency, 1)
	due, err := d.claim(ctx, limit*4)
	if err != nil {
		return 0, err
	}
	var g errgroup.Group
	g.SetLimit(limit)
	for _, w := range due {
		g.Go(func() error { d.deliver(ctx, w); return nil })
	}
	_ = g.Wait() // deliver records every outcome itself
	return len(due), nil
}

func (d *Dispatcher) claim(ctx context.Context, n int) ([]dbgen.ClaimDueWebhooksRow, error) {
	lease := int32(d.cfg.Timeout.Seconds()*2) + 5 //nolint:gosec // small configured value
	due, err := d.q.ClaimDueWebhooks(ctx, dbgen.ClaimDueWebhooksParams{
		LeaseSeconds: lease, MaxRows: int32(n), //nolint:gosec // bounded by Concurrency
	})
	if err != nil {
		return nil, fmt.Errorf("webhooks: claim: %w", err)
	}
	return due, nil
}

func (d *Dispatcher) deliver(ctx context.Context, w dbgen.ClaimDueWebhooksRow) {
	ctx = telemetry.WithTraceparent(ctx, deref(w.Traceparent))
	ctx, span := telemetry.Tracer().Start(ctx, "relay.receipt")
	defer span.End()
	log := d.log.With("job_id", w.JobID, "attempt", w.Attempts)

	err := d.post(ctx, w)
	switch {
	case err == nil:
		telemetry.Webhooks.WithLabelValues("delivered").Inc()
		log.InfoContext(ctx, "receipt delivered")
		d.record(ctx, d.q.MarkWebhookDelivered(ctx, w.JobID))
	case int(w.Attempts) >= d.cfg.MaxAttempts || isPermanent(err):
		telemetry.Webhooks.WithLabelValues("failed").Inc()
		span.RecordError(err)
		log.ErrorContext(ctx, "receipt failed, giving up", "err", err)
		d.record(ctx, d.q.MarkWebhookFailed(ctx, dbgen.MarkWebhookFailedParams{
			JobID: w.JobID, LastError: ptr(err.Error()),
		}))
	default:
		delay := Backoff(int(w.Attempts))
		telemetry.Webhooks.WithLabelValues("retry").Inc()
		log.WarnContext(ctx, "receipt failed, will retry", "err", err, "in", delay)
		d.record(ctx, d.q.ScheduleWebhookRetry(ctx, dbgen.ScheduleWebhookRetryParams{
			JobID: w.JobID, DelaySeconds: int32(delay.Seconds()), LastError: ptr(err.Error()),
		}))
	}
}

// Run keeps up to Concurrency receipts in flight until ctx is done. It
// leases new receipts as soon as a slot frees up, so one slow customer
// response holds one slot, not a whole batch.
func (d *Dispatcher) Run(ctx context.Context, interval time.Duration) {
	limit := int64(max(d.cfg.Concurrency, 1))
	slots := semaphore.NewWeighted(limit)
	defer func() { _ = slots.Acquire(context.WithoutCancel(ctx), limit) }() // drain in-flight sends

	for {
		if err := slots.Acquire(ctx, 1); err != nil {
			return // ctx cancelled
		}
		free := int64(1)
		for free < limit && slots.TryAcquire(1) {
			free++
		}
		due, err := d.claim(ctx, int(free))
		if err != nil && ctx.Err() == nil {
			d.log.ErrorContext(ctx, "receipt dispatch failed", "err", err)
		}
		slots.Release(free - int64(len(due)))
		for _, w := range due {
			go func() {
				defer slots.Release(1)
				d.deliver(ctx, w)
			}()
		}
		if len(due) == 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(interval):
			}
		}
	}
}

// Backoff is exponential from 2s, capped at 5 minutes, with ±20% jitter.
func Backoff(attempt int) time.Duration {
	d := min(2*time.Second<<min(max(attempt-1, 0), 8), 5*time.Minute)
	jitter := 0.8 + 0.4*rand.Float64() //nolint:gosec // jitter needs no crypto randomness
	return time.Duration(float64(d) * jitter).Round(time.Second)
}

func (d *Dispatcher) record(ctx context.Context, err error) {
	if err != nil {
		d.log.ErrorContext(ctx, "could not record receipt state", "err", err)
	}
}
