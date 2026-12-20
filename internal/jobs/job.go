// Package jobs owns the job lifecycle in PostgreSQL:
//
//   - Create saves a job and its outbox row in one transaction.
//   - Apply records a delivery and applies the job's effect exactly once.
//   - Get, Recent, AccountTotal and Stats read it back.
//
// All SQL lives in internal/platform/database/queries and is called through
// the sqlc-generated dbgen package.
package jobs

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/khasherdene-b/relay/internal/platform/database/dbgen"
)

var (
	ErrNotFound = errors.New("job not found")
	// ErrKeyReused means an Idempotency-Key was sent again with a different body.
	ErrKeyReused = errors.New("idempotency key already used for a different job")
	ErrInvalid   = errors.New("invalid job")
)

var accountPattern = regexp.MustCompile(`^[a-z0-9_-]{1,64}$`)

// NewJob is what a client submits: credit AmountCents to Account.
type NewJob struct {
	Account     string `json:"account"`
	AmountCents int64  `json:"amount_cents"`
	// SimulateLostAck makes the worker skip its first acknowledgement.
	// Accepted only when fault injection is enabled (never in production).
	SimulateLostAck bool `json:"simulate_lost_ack"`
}

func (n NewJob) Validate() error {
	if !accountPattern.MatchString(n.Account) {
		return fmt.Errorf("%w: account must match %s", ErrInvalid, accountPattern)
	}
	if n.AmountCents <= 0 {
		return fmt.Errorf("%w: amount_cents must be a positive integer", ErrInvalid)
	}
	return nil
}

// Job is the API view of a job.
type Job struct {
	ID              uuid.UUID  `json:"id"`
	Account         string     `json:"account"`
	AmountCents     int64      `json:"amount_cents"`
	SimulateLostAck bool       `json:"simulate_lost_ack"`
	Status          string     `json:"status"` // queued | done
	Deliveries      int        `json:"deliveries"`
	TraceID         string     `json:"trace_id,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	ProcessedAt     *time.Time `json:"processed_at"`
}

func fromRow(r dbgen.Job) Job {
	return Job{
		ID: r.ID, Account: r.Account, AmountCents: r.AmountCents,
		SimulateLostAck: r.SimulateLostAck, Status: r.Status, Deliveries: int(r.Deliveries),
		TraceID: deref(r.TraceID), CreatedAt: r.CreatedAt, ProcessedAt: r.ProcessedAt,
	}
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
