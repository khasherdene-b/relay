// Package housekeeping runs the worker's periodic chores: deleting old rows
// so tables stop growing, and sampling the gauges that alerts watch.
package housekeeping

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/khasherdene-b/relay/internal/platform/database/dbgen"
	"github.com/khasherdene-b/relay/internal/platform/queue"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

// Retention is how long rows are kept after they stop being useful.
type Retention struct {
	Outbox     time.Duration // published outbox rows
	Deliveries time.Duration // delivery log rows
}

type Housekeeper struct {
	pool      *pgxpool.Pool
	queues    map[string]queue.Queue // label -> queue, e.g. "jobs", "dlq"
	retention Retention
	log       *slog.Logger
}

func New(pool *pgxpool.Pool, queues map[string]queue.Queue, r Retention, log *slog.Logger) *Housekeeper {
	return &Housekeeper{pool: pool, queues: queues, retention: r, log: log}
}

// Sweep deletes expired rows. It takes a transaction-scoped advisory lock, so
// with several worker replicas only one sweeps at a time; the others skip.
func (h *Housekeeper) Sweep(ctx context.Context, now time.Time) (outbox, deliveries int64, err error) {
	err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		locked, err := q.TryHousekeepingLock(ctx)
		if err != nil || !locked {
			return err
		}
		if outbox, err = q.DeletePublishedOutboxBefore(ctx, ptr(now.Add(-h.retention.Outbox))); err != nil {
			return err
		}
		deliveries, err = q.DeleteDeliveriesBefore(ctx, now.Add(-h.retention.Deliveries))
		return err
	})
	if err != nil {
		return 0, 0, fmt.Errorf("housekeeping: sweep: %w", err)
	}
	telemetry.HousekeepingDeleted.WithLabelValues("outbox").Add(float64(outbox))
	telemetry.HousekeepingDeleted.WithLabelValues("deliveries").Add(float64(deliveries))
	return outbox, deliveries, nil
}

// Sample refreshes the backlog gauges from PostgreSQL and the queues.
func (h *Housekeeper) Sample(ctx context.Context) error {
	stats, err := dbgen.New(h.pool).GetStats(ctx)
	if err != nil {
		return fmt.Errorf("housekeeping: stats: %w", err)
	}
	telemetry.OutboxPending.Set(float64(stats.OutboxPending))
	telemetry.ReceiptsPending.Set(float64(stats.ReceiptsPending))
	for label, q := range h.queues {
		d, err := q.Depth(ctx)
		if err != nil {
			return fmt.Errorf("housekeeping: %s depth: %w", label, err)
		}
		telemetry.QueueMessages.WithLabelValues(label, "visible").Set(float64(d.Visible))
		telemetry.QueueMessages.WithLabelValues(label, "in_flight").Set(float64(d.InFlight))
	}
	return nil
}

// Run samples and sweeps every interval until ctx is done.
func (h *Housekeeper) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := h.Sample(ctx); err != nil && ctx.Err() == nil {
			h.log.WarnContext(ctx, "sample failed", "err", err)
		}
		if o, d, err := h.Sweep(ctx, time.Now()); err != nil && ctx.Err() == nil {
			h.log.WarnContext(ctx, "sweep failed", "err", err)
		} else if o+d > 0 {
			h.log.InfoContext(ctx, "retention sweep", "outbox_deleted", o, "deliveries_deleted", d)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func ptr[T any](v T) *T { return &v }
