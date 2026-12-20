package httpapi_test

import (
	"context"

	"github.com/google/uuid"

	"github.com/khasherdene-b/relay/internal/jobs"
)

// fakeStore keeps jobs in a map and reuses the real validation.
type fakeStore struct{ jobs map[uuid.UUID]jobs.Job }

func (f *fakeStore) Create(_ context.Context, id uuid.UUID, n jobs.NewJob) (jobs.Job, bool, error) {
	if err := n.Validate(); err != nil {
		return jobs.Job{}, false, err
	}
	if j, ok := f.jobs[id]; ok {
		if j.AmountCents != n.AmountCents || j.Account != n.Account {
			return jobs.Job{}, false, jobs.ErrKeyReused
		}
		return j, false, nil
	}
	j := jobs.Job{ID: id, Account: n.Account, AmountCents: n.AmountCents, Status: "queued"}
	f.jobs[id] = j
	return j, true, nil
}

func (f *fakeStore) Get(_ context.Context, id uuid.UUID) (jobs.Job, error) {
	if j, ok := f.jobs[id]; ok {
		return j, nil
	}
	return jobs.Job{}, jobs.ErrNotFound
}

func (f *fakeStore) Recent(context.Context, int) ([]jobs.JobDetail, error) {
	return []jobs.JobDetail{}, nil
}

func (f *fakeStore) AccountTotal(_ context.Context, a string) (jobs.Total, error) {
	return jobs.Total{Account: a}, nil
}

func (f *fakeStore) Stats(context.Context) (jobs.Stats, error) { return jobs.Stats{}, nil }
