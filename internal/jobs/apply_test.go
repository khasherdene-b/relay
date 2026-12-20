package jobs_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/khasherdene-b/relay/internal/jobs"
	"github.com/khasherdene-b/relay/internal/platform/database/dbtest"

	"github.com/google/uuid"
)

func TestApplyCountsAJobOnce(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	ctx := context.Background()
	j := newJob(t, s, jobs.NewJob{Account: "acct_demo", AmountCents: 1250})

	res, err := s.Apply(ctx, j.ID, 1)
	if err != nil || res.Outcome != jobs.Applied {
		t.Fatalf("first delivery: %+v %v", res, err)
	}
	got, _ := s.Get(ctx, j.ID)
	if got.Status != "done" || got.ProcessedAt == nil || got.Deliveries != 1 {
		t.Fatalf("after apply: %+v", got)
	}
	if tot := total(t, s, "acct_demo"); tot.TotalCents != 1250 || tot.Jobs != 1 {
		t.Fatalf("total = %+v", tot)
	}
}

// The story from the portfolio explainer: the result is saved, the ack is
// lost, the message comes back.
func TestRedeliveryAfterCommitIsADuplicate(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	ctx := context.Background()
	j := newJob(t, s, jobs.NewJob{Account: "acct_demo", AmountCents: 1250})

	for receive := 1; receive <= 3; receive++ {
		res, err := s.Apply(ctx, j.ID, receive)
		if err != nil {
			t.Fatal(err)
		}
		want := jobs.Duplicate
		if receive == 1 {
			want = jobs.Applied
		}
		if res.Outcome != want {
			t.Fatalf("delivery %d: outcome %s, want %s", receive, res.Outcome, want)
		}
	}
	if tot := total(t, s, "acct_demo"); tot.TotalCents != 1250 || tot.Jobs != 1 {
		t.Fatalf("total after 3 deliveries = %+v, want 1250 from 1 job", tot)
	}
	st, _ := s.Stats(ctx)
	if st.Deliveries != 3 || st.DuplicatesSkipped != 2 || st.Applied != 1 {
		t.Fatalf("stats = %+v", st)
	}
}

// Two workers can hold the same message when a visibility timeout expires
// mid-processing. The ledger must still count it once.
func TestConcurrentDeliveriesOfOneJobApplyOnce(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	ctx := context.Background()
	j := newJob(t, s, jobs.NewJob{Account: "acct_demo", AmountCents: 700})

	const workers = 16
	var wg sync.WaitGroup
	outcomes := make(chan jobs.Outcome, workers)
	for i := range workers {
		wg.Go(func() {
			res, err := s.Apply(ctx, j.ID, i+1)
			if err != nil {
				t.Error(err)
				return
			}
			outcomes <- res.Outcome
		})
	}
	wg.Wait()
	close(outcomes)

	applied := 0
	for o := range outcomes {
		if o == jobs.Applied {
			applied++
		}
	}
	if applied != 1 {
		t.Fatalf("applied %d times, want 1", applied)
	}
	if tot := total(t, s, "acct_demo"); tot.TotalCents != 700 || tot.Jobs != 1 {
		t.Fatalf("total = %+v", tot)
	}
}

func TestDistinctJobsAllCount(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	ctx := context.Background()
	for _, cents := range []int64{100, 250, 650} {
		j := newJob(t, s, jobs.NewJob{Account: "acct_demo", AmountCents: cents})
		if _, err := s.Apply(ctx, j.ID, 1); err != nil {
			t.Fatal(err)
		}
	}
	if tot := total(t, s, "acct_demo"); tot.TotalCents != 1000 || tot.Jobs != 3 {
		t.Fatalf("total = %+v, want 1000 from 3 jobs", tot)
	}
}

func TestApplyUnknownJob(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	if _, err := s.Apply(context.Background(), uuid.New(), 1); !errors.Is(err, jobs.ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestRecentIncludesDeliveryLogNewestFirst(t *testing.T) {
	s := jobs.NewStore(dbtest.New(t))
	ctx := context.Background()
	older := newJob(t, s, jobs.NewJob{Account: "acct_demo", AmountCents: 100})
	newer := newJob(t, s, jobs.NewJob{Account: "acct_demo", AmountCents: 200})
	for receive := 1; receive <= 2; receive++ {
		if _, err := s.Apply(ctx, older.ID, receive); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Recent(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != newer.ID || len(got[0].DeliveryLog) != 0 {
		t.Fatalf("recent = %+v", got)
	}
	log := got[1].DeliveryLog
	if len(log) != 2 || log[0].Outcome != "applied" || log[1].Outcome != "duplicate" || log[1].ReceiveCount != 2 {
		t.Fatalf("delivery log = %+v", log)
	}
}
