package worker_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/outbox"
	"github.com/khasherdene-b/relay/internal/platform/database/dbtest"
	"github.com/khasherdene-b/relay/internal/platform/queue"
	"github.com/khasherdene-b/relay/internal/platform/queue/queuetest"
	"github.com/khasherdene-b/relay/internal/worker"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func drain(t *testing.T, ctx context.Context, q *queuetest.Memory, w *worker.Worker) {
	t.Helper()
	msgs, err := q.Receive(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		w.Handle(ctx, m)
	}
}

func body(id uuid.UUID) string {
	raw, _ := json.Marshal(outbox.Body{JobID: id})
	return string(raw)
}

// The full path: store -> outbox -> queue -> worker -> ledger, with the
// first acknowledgement lost, and a receipt queued exactly once.
func TestLostAckIsRedeliveredAndCountedOnce(t *testing.T) {
	pool := dbtest.New(t)
	store := jobs.NewStore(pool, jobs.WithReceipts())
	ctx := context.Background()
	q := queuetest.NewMemory()
	w := worker.New(q, store, quiet, 4, 0)

	j, _, err := store.Create(ctx, uuid.New(),
		jobs.NewJob{Account: "acct_demo", AmountCents: 1250, SimulateLostAck: true})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := outbox.NewPublisher(pool, q, quiet).PublishOnce(ctx); err != nil {
		t.Fatal(err)
	}

	drain(t, ctx, q, w) // delivery 1: committed, ack withheld
	if q.Pending() != 1 {
		t.Fatalf("message should still be in flight, pending = %d", q.Pending())
	}
	q.Redeliver()       // the visibility timeout expires
	drain(t, ctx, q, w) // delivery 2: duplicate, acknowledged

	got, _ := store.Get(ctx, j.ID)
	tot, _ := store.AccountTotal(ctx, "acct_demo")
	st, _ := store.Stats(ctx)
	if q.Pending() != 0 || got.Deliveries != 2 || tot.TotalCents != 1250 ||
		st.DuplicatesSkipped != 1 || st.ReceiptsPending != 1 {
		t.Fatalf("pending=%d deliveries=%d total=%d duplicates=%d receipts=%d, want 0/2/1250/1/1",
			q.Pending(), got.Deliveries, tot.TotalCents, st.DuplicatesSkipped, st.ReceiptsPending)
	}
}

// The publisher sent the same job twice (it crashed before marking the row).
func TestDuplicatePublishIsCountedOnce(t *testing.T) {
	pool := dbtest.New(t)
	store := jobs.NewStore(pool)
	ctx := context.Background()
	q := queuetest.NewMemory()
	j, _, _ := store.Create(ctx, uuid.New(), jobs.NewJob{Account: "acct_demo", AmountCents: 300})
	q.SendBodies(body(j.ID), body(j.ID))

	drain(t, ctx, q, worker.New(q, store, quiet, 4, 0))

	if tot, _ := store.AccountTotal(ctx, "acct_demo"); tot.TotalCents != 300 || q.Pending() != 0 {
		t.Fatalf("total = %d, pending = %d; want 300, 0", tot.TotalCents, q.Pending())
	}
}

// The worker's span continues the trace that arrived on the message.
func TestHandleContinuesTheMessageTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	otel.SetTracerProvider(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder)))
	t.Cleanup(func() { otel.SetTracerProvider(sdktrace.NewTracerProvider()) })

	const traceID = "4bf92f3577b34da6a3ce929d0e0e4736"
	q := queuetest.NewMemory()
	_ = q.Send(context.Background(), []queue.Outgoing{{
		Body:       body(uuid.New()),
		Attributes: map[string]string{outbox.TraceAttribute: "00-" + traceID + "-00f067aa0ba902b7-01"},
	}})
	drain(t, context.Background(), q, worker.New(q, okApplier{}, quiet, 1, 0))

	spans := recorder.Ended()
	if len(spans) != 1 || spans[0].SpanContext().TraceID().String() != traceID {
		t.Fatalf("spans = %v, want one span in trace %s", spans, traceID)
	}
}

// A job slower than the visibility timeout keeps its message hidden.
func TestHeartbeatExtendsVisibilityWhileApplying(t *testing.T) {
	q := queuetest.NewMemory()
	q.SendBodies(body(uuid.New()))
	w := worker.New(q, okApplier{delay: 250 * time.Millisecond}, quiet, 1, 100*time.Millisecond)
	drain(t, context.Background(), q, w)
	if len(q.Extended) < 3 {
		t.Fatalf("extended %d times in 250ms at a 50ms heartbeat, want at least 3", len(q.Extended))
	}
}

func TestFailuresLeaveTheMessageForRedelivery(t *testing.T) {
	cases := map[string]struct {
		body string
		err  error
	}{
		"unreadable body": {body: "not json"},
		"nil job id":      {body: `{"job_id":"00000000-0000-0000-0000-000000000000"}`},
		"unknown job":     {body: body(uuid.New()), err: jobs.ErrNotFound},
		"database error":  {body: body(uuid.New()), err: context.DeadlineExceeded},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			q := queuetest.NewMemory()
			q.SendBodies(c.body)
			drain(t, context.Background(), q, worker.New(q, okApplier{err: c.err}, quiet, 1, 0))
			if q.Pending() != 1 {
				t.Fatal("message was acknowledged; it should stay for redelivery or the DLQ")
			}
		})
	}
}

func TestRunHandlesMessagesUntilCancelled(t *testing.T) {
	q := queuetest.NewMemory()
	calls := make(chan uuid.UUID, 3)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { worker.New(q, okApplier{calls: calls}, quiet, 2, 0).Run(ctx); close(done) }()

	for range 3 {
		q.SendBodies(body(uuid.New()))
		<-calls
	}
	cancel()
	<-done
	if q.Pending() != 0 {
		t.Fatalf("pending = %d, want every handled message deleted", q.Pending())
	}
}

// okApplier is a fake Applier: it can fail, be slow, or report calls.
type okApplier struct {
	err   error
	delay time.Duration
	calls chan uuid.UUID
}

func (a okApplier) Apply(_ context.Context, id uuid.UUID, _ int) (jobs.Result, error) {
	time.Sleep(a.delay)
	if a.calls != nil {
		a.calls <- id
	}
	if a.err != nil {
		return jobs.Result{}, a.err
	}
	return jobs.Result{Outcome: jobs.Applied}, nil
}
