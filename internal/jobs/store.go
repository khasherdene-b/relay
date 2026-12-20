package jobs

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/khasherdene-b/relay/internal/platform/database/dbgen"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

type Store struct {
	pool     *pgxpool.Pool
	q        *dbgen.Queries
	receipts bool
}

// Option configures a Store.
type Option func(*Store)

// WithReceipts makes Apply queue a receipt webhook for every counted job.
func WithReceipts() Option { return func(s *Store) { s.receipts = true } }

func NewStore(pool *pgxpool.Pool, opts ...Option) *Store {
	s := &Store{pool: pool, q: dbgen.New(pool)}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// inTx runs fn with queries bound to one transaction.
func (s *Store) inTx(ctx context.Context, fn func(q *dbgen.Queries) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error { return fn(s.q.WithTx(tx)) })
}

// Create inserts the job and its outbox row in one transaction, so a job is
// never saved without being queued, or queued without being saved. The
// caller's trace context is stored with both, so the worker can continue it.
//
// Sending the same id again returns the existing job (created == false) if
// the body matches, or ErrKeyReused if it does not.
func (s *Store) Create(ctx context.Context, id uuid.UUID, n NewJob) (job Job, created bool, err error) {
	if err := n.Validate(); err != nil {
		return Job{}, false, err
	}
	err = s.inTx(ctx, func(q *dbgen.Queries) error {
		rows, err := q.InsertJob(ctx, dbgen.InsertJobParams{
			ID: id, Account: n.Account, AmountCents: n.AmountCents,
			SimulateLostAck: n.SimulateLostAck, TraceID: ptr(telemetry.TraceID(ctx)),
		})
		if err != nil {
			return err
		}
		if created = rows == 1; created {
			if err := q.InsertOutbox(ctx, dbgen.InsertOutboxParams{
				JobID: id, Traceparent: ptr(telemetry.Traceparent(ctx)),
			}); err != nil {
				return err
			}
		}
		row, err := q.GetJob(ctx, id)
		job = fromRow(row)
		return err
	})
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23514" { // check_violation
		return Job{}, false, fmt.Errorf("%w: %s", ErrInvalid, pgErr.ConstraintName)
	}
	if err != nil {
		return Job{}, false, err
	}
	if !created && (job.Account != n.Account || job.AmountCents != n.AmountCents ||
		job.SimulateLostAck != n.SimulateLostAck) {
		return Job{}, false, ErrKeyReused
	}
	return job, created, nil
}

func (s *Store) Get(ctx context.Context, id uuid.UUID) (Job, error) {
	row, err := s.q.GetJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	return fromRow(row), err
}
