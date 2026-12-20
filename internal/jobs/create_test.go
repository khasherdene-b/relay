package jobs_test

import (
	"context"
	"errors"
	"testing"

	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/platform/database/dbtest"

	"github.com/google/uuid"
)

func TestCreateWritesJobAndOutboxTogether(t *testing.T) {
	pool := dbtest.New(t)
	s := jobs.NewStore(pool)
	j := newJob(t, s, jobs.NewJob{Account: "acct_demo", AmountCents: 1250})

	if j.Status != "queued" || j.Deliveries != 0 {
		t.Fatalf("new job = %+v", j)
	}
	var outbox int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM outbox WHERE job_id = $1 AND published_at IS NULL", j.ID).Scan(&outbox); err != nil {
		t.Fatal(err)
	}
	if outbox != 1 {
		t.Fatalf("outbox rows = %d, want 1", outbox)
	}
}

func TestCreateWithSameKeyReturnsTheExistingJob(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	ctx := context.Background()
	id := uuid.New()
	n := jobs.NewJob{Account: "acct_demo", AmountCents: 500}

	first, created, err := s.Create(ctx, id, n)
	if err != nil || !created {
		t.Fatalf("first: %v %v", created, err)
	}
	again, created, err := s.Create(ctx, id, n)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("retry: created=%v id=%v err=%v", created, again.ID, err)
	}
	if st, _ := s.Stats(ctx); st.OutboxPending != 1 {
		t.Fatalf("retry queued a second message: outbox pending = %d", st.OutboxPending)
	}
}

func TestCreateWithReusedKeyAndDifferentBodyConflicts(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	ctx := context.Background()
	id := uuid.New()
	if _, _, err := s.Create(ctx, id, jobs.NewJob{Account: "acct_demo", AmountCents: 500}); err != nil {
		t.Fatal(err)
	}
	_, _, err := s.Create(ctx, id, jobs.NewJob{Account: "acct_demo", AmountCents: 501})
	if !errors.Is(err, jobs.ErrKeyReused) {
		t.Fatalf("err = %v, want ErrKeyReused", err)
	}
}

func TestCreateRejectsInvalidInput(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	for _, n := range []jobs.NewJob{
		{Account: "acct_demo", AmountCents: 0},
		{Account: "acct_demo", AmountCents: -5},
		{Account: "", AmountCents: 10},
		{Account: "Has Spaces", AmountCents: 10},
	} {
		if _, _, err := s.Create(context.Background(), uuid.New(), n); !errors.Is(err, jobs.ErrInvalid) {
			t.Errorf("%+v: err = %v, want ErrInvalid", n, err)
		}
	}
}
