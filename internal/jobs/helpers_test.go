package jobs_test

import (
	"context"
	"testing"

	"github.com/khasherdene-b/relay/internal/jobs"

	"github.com/google/uuid"
)

func newJob(t *testing.T, s *jobs.Store, n jobs.NewJob) jobs.Job {
	t.Helper()
	j, created, err := s.Create(context.Background(), uuid.New(), n)
	if err != nil || !created {
		t.Fatalf("create: created=%v err=%v", created, err)
	}
	return j
}

func total(t *testing.T, s *jobs.Store, account string) jobs.Total {
	t.Helper()
	tot, err := s.AccountTotal(context.Background(), account)
	if err != nil {
		t.Fatal(err)
	}
	return tot
}
