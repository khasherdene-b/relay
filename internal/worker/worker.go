// Package worker receives queue messages and applies their jobs.
package worker

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"
	"golang.org/x/sync/errgroup"

	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/outbox"
	"github.com/khasherdene-b/relay/internal/platform/queue"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

// Applier records one delivery; *jobs.Store implements it.
type Applier interface {
	Apply(ctx context.Context, id uuid.UUID, receiveCount int) (jobs.Result, error)
}

type Worker struct {
	queue       queue.Queue
	jobs        Applier
	log         *slog.Logger
	concurrency int
	visibility  time.Duration
}

// New returns a worker. visibility must match the queue's visibility timeout:
// the heartbeat re-extends it at half that interval while a job is running.
func New(q queue.Queue, a Applier, log *slog.Logger, concurrency int, visibility time.Duration) *Worker {
	return &Worker{queue: q, jobs: a, log: log, concurrency: max(concurrency, 1), visibility: visibility}
}

// Handle processes one delivery and acknowledges it only after the database
// transaction has committed. Any failure leaves the message undeleted, so the
// queue redelivers it, and after the redrive limit moves it to the DLQ.
func (w *Worker) Handle(ctx context.Context, m queue.Message) {
	ctx = telemetry.WithTraceparent(ctx, m.Attributes[outbox.TraceAttribute])
	ctx, span := telemetry.Tracer().Start(ctx, "relay.process", trace.WithSpanKind(trace.SpanKindConsumer),
		trace.WithAttributes(attribute.Int("messaging.sqs.receive_count", m.ReceiveCount)))
	defer span.End()

	var body outbox.Body
	if err := json.Unmarshal([]byte(m.Body), &body); err != nil || body.JobID == uuid.Nil {
		w.leave(ctx, span, "unreadable", "unreadable message, leaving it for the dead-letter queue", m)
		return
	}
	span.SetAttributes(attribute.String("relay.job_id", body.JobID.String()))
	log := w.log.With("job_id", body.JobID, "receive_count", m.ReceiveCount)

	stop := w.heartbeat(ctx, m.ReceiptHandle)
	start := time.Now()
	res, err := w.jobs.Apply(ctx, body.JobID, m.ReceiveCount)
	telemetry.ApplySeconds.Observe(time.Since(start).Seconds())
	stop()

	switch {
	case errors.Is(err, jobs.ErrNotFound):
		w.leave(ctx, span, "unknown_job", "message for an unknown job, leaving it for the dead-letter queue", m)
		return
	case err != nil:
		span.RecordError(err)
		w.leave(ctx, span, "failed", "apply failed, the queue will redeliver", m, "err", err)
		return
	}
	telemetry.Deliveries.WithLabelValues(string(res.Outcome)).Inc()
	span.SetAttributes(attribute.String("relay.outcome", string(res.Outcome)))
	log.InfoContext(ctx, "delivery recorded", "outcome", res.Outcome)

	if res.SimulateLostAck && m.ReceiveCount == 1 {
		span.AddEvent("simulated lost acknowledgement")
		log.WarnContext(ctx, "simulated lost acknowledgement: committed but not deleting")
		return
	}
	if err := w.queue.Delete(ctx, m.ReceiptHandle); err != nil {
		// The commit stands. The redelivery that follows will be a duplicate.
		span.RecordError(err)
		log.ErrorContext(ctx, "delete failed after commit", "err", err)
	}
}

// leave records a delivery that is deliberately not acknowledged.
func (w *Worker) leave(ctx context.Context, span trace.Span, outcome, msg string, m queue.Message, attrs ...any) {
	telemetry.Deliveries.WithLabelValues(outcome).Inc()
	span.SetStatus(codes.Error, outcome)
	w.log.ErrorContext(ctx, msg, append(attrs, "receive_count", m.ReceiveCount)...)
}

// Run long-polls until ctx is cancelled, handling each received batch with
// up to `concurrency` messages in parallel. Messages already being handled
// finish with a grace period, so a commit is not cut off before its ack.
func (w *Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		msgs, err := w.queue.Receive(ctx, 10)
		if err != nil {
			if ctx.Err() == nil {
				w.log.ErrorContext(ctx, "receive failed", "err", err)
				sleep(ctx, time.Second)
			}
			continue
		}
		grace, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		var g errgroup.Group
		g.SetLimit(w.concurrency)
		for _, m := range msgs {
			g.Go(func() error { w.Handle(grace, m); return nil })
		}
		_ = g.Wait() // Handle never returns an error; failures are left for redelivery.
		cancel()
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
