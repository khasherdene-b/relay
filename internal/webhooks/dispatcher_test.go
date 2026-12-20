package webhooks_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/platform/database/dbtest"
	"github.com/khasherdene-b/relay/internal/webhooks"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// countedJob creates a job and applies it, which queues its receipt.
func countedJob(t *testing.T, pool *pgxpool.Pool, lostAck bool) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	store := jobs.NewStore(pool, jobs.WithReceipts())
	j, _, err := store.Create(ctx, uuid.New(), jobs.NewJob{Account: "acct_demo", AmountCents: 1250, SimulateLostAck: lostAck})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Apply(ctx, j.ID, 1); err != nil {
		t.Fatal(err)
	}
	return j.ID
}

// receiverStub records requests and answers with the next status in line.
type receiverStub struct {
	mu       sync.Mutex
	statuses []int
	requests []*http.Request
	bodies   [][]byte
}

func (r *receiverStub) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	r.mu.Lock()
	defer r.mu.Unlock()
	body, _ := io.ReadAll(req.Body)
	r.requests, r.bodies = append(r.requests, req), append(r.bodies, body)
	status := http.StatusOK
	if len(r.statuses) > 0 {
		status, r.statuses = r.statuses[0], r.statuses[1:]
	}
	w.WriteHeader(status)
}

func dispatcher(pool *pgxpool.Pool, url string, maxAttempts int) *webhooks.Dispatcher {
	return webhooks.NewDispatcher(pool, webhooks.Config{
		URL: url, Secret: secret, MaxAttempts: maxAttempts, Timeout: time.Second, Concurrency: 4, Faults: true,
	}, quiet)
}

func receipt(t *testing.T, pool *pgxpool.Pool) *jobs.Receipt {
	t.Helper()
	list, err := jobs.NewStore(pool).Recent(context.Background(), 1)
	if err != nil || len(list) != 1 {
		t.Fatalf("recent: %v", err)
	}
	return list[0].Receipt
}

func TestDeliversASignedReceiptWithIdempotencyKey(t *testing.T) {
	pool := dbtest.New(t)
	id := countedJob(t, pool, true)
	stub := &receiverStub{}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	if n, err := dispatcher(pool, srv.URL, 3).DispatchOnce(context.Background()); err != nil || n != 1 {
		t.Fatalf("dispatch: n=%d err=%v", n, err)
	}
	req, body := stub.requests[0], stub.bodies[0]
	if req.Header.Get(webhooks.HeaderIdempotency) != id.String() || req.Header.Get(webhooks.HeaderAttempt) != "1" ||
		req.Header.Get(webhooks.HeaderTestFault) != "lost-response" {
		t.Fatalf("headers = %v", req.Header)
	}
	if err := webhooks.Verify(secret, req.Header.Get(webhooks.HeaderSignature), body, time.Now(), time.Minute); err != nil {
		t.Fatalf("signature: %v", err)
	}
	var e webhooks.Event
	if json.Unmarshal(body, &e) != nil || e.Type != "job.completed" || e.JobID != id || e.AmountCents != 1250 {
		t.Fatalf("event = %s", body)
	}
	if r := receipt(t, pool); r.Status != "delivered" || r.Attempts != 1 {
		t.Fatalf("receipt = %+v", r)
	}
}

func TestServerErrorIsRetriedLater(t *testing.T) {
	pool := dbtest.New(t)
	countedJob(t, pool, false)
	srv := httptest.NewServer(&receiverStub{statuses: []int{http.StatusServiceUnavailable}})
	defer srv.Close()

	d := dispatcher(pool, srv.URL, 3)
	_, _ = d.DispatchOnce(context.Background())
	if r := receipt(t, pool); r.Status != "pending" || r.Attempts != 1 {
		t.Fatalf("after 503: %+v, want pending after 1 attempt", r)
	}
	// Not due yet: backoff pushed next_attempt_at into the future.
	if n, _ := d.DispatchOnce(context.Background()); n != 0 {
		t.Fatalf("retried %d receipts before the backoff elapsed", n)
	}
}

func TestClientErrorFailsImmediately(t *testing.T) {
	pool := dbtest.New(t)
	countedJob(t, pool, false)
	srv := httptest.NewServer(&receiverStub{statuses: []int{http.StatusBadRequest}})
	defer srv.Close()

	_, _ = dispatcher(pool, srv.URL, 5).DispatchOnce(context.Background())
	if r := receipt(t, pool); r.Status != "failed" {
		t.Fatalf("after 400: %+v, want failed", r)
	}
}

func TestGivesUpAfterMaxAttempts(t *testing.T) {
	pool := dbtest.New(t)
	countedJob(t, pool, false)
	srv := httptest.NewServer(&receiverStub{statuses: []int{http.StatusBadGateway}})
	defer srv.Close()

	_, _ = dispatcher(pool, srv.URL, 1).DispatchOnce(context.Background())
	if r := receipt(t, pool); r.Status != "failed" || r.Attempts != 1 {
		t.Fatalf("receipt = %+v, want failed after 1 attempt", r)
	}
}

// One slow customer response must not stall the others.
func TestSlowResponsesDoNotBlockOtherReceipts(t *testing.T) {
	pool := dbtest.New(t)
	for range 8 {
		countedJob(t, pool, false)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(200 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	start := time.Now()
	n, err := dispatcher(pool, srv.URL, 3).DispatchOnce(context.Background())
	if err != nil || n != 8 {
		t.Fatalf("dispatch: n=%d err=%v", n, err)
	}
	// 8 receipts x 200ms, 4 at a time: about 400ms, not 1.6s.
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("took %s: receipts were sent one at a time", elapsed)
	}
}

func TestRunDeliversUntilCancelled(t *testing.T) {
	pool := dbtest.New(t)
	for range 5 {
		countedJob(t, pool, false)
	}
	stub := &receiverStub{}
	srv := httptest.NewServer(stub)
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { dispatcher(pool, srv.URL, 3).Run(ctx, 10*time.Millisecond); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st, _ := jobs.NewStore(pool).Stats(ctx); st.ReceiptsDelivered == 5 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	<-done
	if st, _ := jobs.NewStore(pool).Stats(context.Background()); st.ReceiptsDelivered != 5 {
		t.Fatalf("delivered %d of 5", st.ReceiptsDelivered)
	}
}
