package outbox_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"

	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/outbox"
	"github.com/khasherdene-b/relay/internal/platform/database/dbtest"
	"github.com/khasherdene-b/relay/internal/platform/queue/queuetest"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func createJob(t *testing.T, ctx context.Context, store *jobs.Store) jobs.Job {
	t.Helper()
	j, _, err := store.Create(ctx, uuid.New(), jobs.NewJob{Account: "acct_demo", AmountCents: 10})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestPublishSendsJobIDsAndMarksRows(t *testing.T) {
	pool := dbtest.New(t)
	store := jobs.NewStore(pool)
	ctx := context.Background()
	want := map[uuid.UUID]bool{}
	for range 3 {
		want[createJob(t, ctx, store).ID] = true
	}

	q := queuetest.NewMemory()
	p := outbox.NewPublisher(pool, q, quiet)
	if n, err := p.PublishOnce(ctx); err != nil || n != 3 {
		t.Fatalf("publish: n=%d err=%v", n, err)
	}
	for _, m := range q.Sent {
		var b outbox.Body
		if err := json.Unmarshal([]byte(m.Body), &b); err != nil || !want[b.JobID] {
			t.Fatalf("unexpected body %s (%v)", m.Body, err)
		}
	}
	if n, _ := p.PublishOnce(ctx); n != 0 {
		t.Fatalf("second publish sent %d, want 0", n)
	}
}

// The trace that created the job travels with the message.
func TestPublishCarriesTheJobsTraceContext(t *testing.T) {
	otel.SetTracerProvider(sdktrace.NewTracerProvider())
	t.Cleanup(func() { otel.SetTracerProvider(sdktrace.NewTracerProvider()) })

	pool := dbtest.New(t)
	store := jobs.NewStore(pool)
	ctx, span := otel.Tracer("test").Start(context.Background(), "POST /v1/jobs")
	j := createJob(t, ctx, store)
	span.End()

	q := queuetest.NewMemory()
	if _, err := outbox.NewPublisher(pool, q, quiet).PublishOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	traceID := span.SpanContext().TraceID().String()
	if j.TraceID != traceID {
		t.Fatalf("job trace id = %q, want %q", j.TraceID, traceID)
	}
	if tp := q.Sent[0].Attributes[outbox.TraceAttribute]; !strings.Contains(tp, traceID) {
		t.Fatalf("traceparent attribute %q does not carry trace %s", tp, traceID)
	}
}

func TestFailedSendLeavesRowsForTheNextAttempt(t *testing.T) {
	pool := dbtest.New(t)
	store := jobs.NewStore(pool)
	ctx := context.Background()
	createJob(t, ctx, store)

	q := queuetest.NewMemory()
	q.FailSend = errors.New("queue unavailable")
	p := outbox.NewPublisher(pool, q, quiet)

	if _, err := p.PublishOnce(ctx); err == nil {
		t.Fatal("want the send error")
	}
	if st, _ := store.Stats(ctx); st.OutboxPending != 1 {
		t.Fatalf("outbox pending = %d after failed send, want 1", st.OutboxPending)
	}
	if n, err := p.PublishOnce(ctx); err != nil || n != 1 {
		t.Fatalf("retry: n=%d err=%v", n, err)
	}
}

func TestRunPublishesUntilCancelled(t *testing.T) {
	pool := dbtest.New(t)
	ctx, cancel := context.WithCancel(context.Background())
	createJob(t, ctx, jobs.NewStore(pool))
	q := queuetest.NewMemory()
	done := make(chan struct{})
	go func() { outbox.NewPublisher(pool, q, quiet).Run(ctx, 10*time.Millisecond); close(done) }()

	deadline := time.Now().Add(5 * time.Second)
	for q.Pending() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done
	if q.Pending() != 1 {
		t.Fatalf("pending = %d, want 1", q.Pending())
	}
}
