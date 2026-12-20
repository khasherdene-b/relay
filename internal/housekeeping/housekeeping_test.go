package housekeeping_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/khasherdene-b/relay/internal/housekeeping"
	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/outbox"
	"github.com/khasherdene-b/relay/internal/platform/database/dbtest"
	"github.com/khasherdene-b/relay/internal/platform/queue"
	"github.com/khasherdene-b/relay/internal/platform/queue/queuetest"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func TestSweepDeletesOnlyExpiredRows(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	store := jobs.NewStore(pool)
	j, _, _ := store.Create(ctx, uuid.New(), jobs.NewJob{Account: "acct_demo", AmountCents: 10})
	if _, err := outbox.NewPublisher(pool, queuetest.NewMemory(), quiet).PublishOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Apply(ctx, j.ID, 1); err != nil {
		t.Fatal(err)
	}

	h := housekeeping.New(pool, nil, housekeeping.Retention{Outbox: time.Hour, Deliveries: 24 * time.Hour}, quiet)
	if o, d, err := h.Sweep(ctx, time.Now()); err != nil || o != 0 || d != 0 {
		t.Fatalf("fresh rows deleted: outbox=%d deliveries=%d err=%v", o, d, err)
	}
	if o, d, err := h.Sweep(ctx, time.Now().Add(48*time.Hour)); err != nil || o != 1 || d != 1 {
		t.Fatalf("two days later: outbox=%d deliveries=%d err=%v, want 1/1", o, d, err)
	}
	// The ledger and totals are never touched by retention.
	if tot, _ := store.AccountTotal(ctx, "acct_demo"); tot.TotalCents != 10 {
		t.Fatalf("total = %d after sweep, want 10", tot.TotalCents)
	}
}

func TestSampleSetsBacklogGauges(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	_, _, _ = jobs.NewStore(pool).Create(ctx, uuid.New(), jobs.NewJob{Account: "acct_demo", AmountCents: 10})
	q := queuetest.NewMemory()
	q.SendBodies("a", "b")

	h := housekeeping.New(pool, map[string]queue.Queue{"jobs": q}, housekeeping.Retention{}, quiet)
	if err := h.Sample(ctx); err != nil {
		t.Fatal(err)
	}
	if v := testutil.ToFloat64(telemetry.OutboxPending); v != 1 {
		t.Fatalf("outbox pending gauge = %v, want 1", v)
	}
	if v := testutil.ToFloat64(telemetry.QueueMessages.WithLabelValues("jobs", "visible")); v != 2 {
		t.Fatalf("queue visible gauge = %v, want 2", v)
	}
}
