// Package outbox moves committed jobs from the outbox table onto the queue.
package outbox

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"github.com/khasherdene-b/relay/internal/platform/database/dbgen"
	"github.com/khasherdene-b/relay/internal/platform/queue"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Body is the queue message. It carries only the job ID: the worker reads the
// job itself from PostgreSQL, so a message can never disagree with the row.
type Body struct {
	JobID uuid.UUID `json:"job_id"`
}

// TraceAttribute is the message attribute carrying the job's W3C traceparent.
const TraceAttribute = "traceparent"

type Publisher struct {
	pool  *pgxpool.Pool
	queue queue.Queue
	batch int32
	log   *slog.Logger
}

func NewPublisher(pool *pgxpool.Pool, q queue.Queue, log *slog.Logger) *Publisher {
	return &Publisher{pool: pool, queue: q, batch: 50, log: log}
}

// PublishOnce sends one batch of unpublished rows and marks them published.
// The rows are locked with SKIP LOCKED, so several publishers can run.
//
// The send happens before the commit. If the process dies in between, the
// rows stay unpublished and are sent again: the queue may get a duplicate,
// never a gap. The worker's ledger turns that duplicate into a no-op.
func (p *Publisher) PublishOnce(ctx context.Context) (int, error) {
	var sent int
	err := pgx.BeginFunc(ctx, p.pool, func(tx pgx.Tx) error {
		q := dbgen.New(tx)
		rows, err := q.LockUnpublished(ctx, p.batch)
		if err != nil || len(rows) == 0 {
			return err
		}
		ids := make([]int64, len(rows))
		msgs := make([]queue.Outgoing, len(rows))
		for i, r := range rows {
			raw, err := json.Marshal(Body{JobID: r.JobID})
			if err != nil {
				return fmt.Errorf("outbox: encode: %w", err)
			}
			ids[i] = r.ID
			msgs[i] = queue.Outgoing{Body: string(raw)}
			if r.Traceparent != nil {
				msgs[i].Attributes = map[string]string{TraceAttribute: *r.Traceparent}
			}
		}
		if err := p.queue.Send(ctx, msgs); err != nil {
			return err
		}
		if err := q.MarkPublished(ctx, ids); err != nil {
			return err
		}
		sent = len(ids)
		return nil
	})
	if err == nil {
		telemetry.OutboxPublished.Add(float64(sent))
	}
	return sent, err
}

// Run polls until ctx is done. It drains quickly when there is work and
// waits interval when there is none or when a send fails.
func (p *Publisher) Run(ctx context.Context, interval time.Duration) {
	for {
		n, err := p.PublishOnce(ctx)
		if err != nil && ctx.Err() == nil {
			telemetry.OutboxErrors.Inc()
			p.log.ErrorContext(ctx, "outbox publish failed", "err", err)
		}
		if n > 0 {
			p.log.InfoContext(ctx, "outbox published", "messages", n)
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(interval):
		}
	}
}
