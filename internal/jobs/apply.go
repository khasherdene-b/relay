package jobs

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/khasherdene-b/relay/internal/platform/database/dbgen"
	"github.com/khasherdene-b/relay/internal/platform/telemetry"
)

// Outcome of one delivery.
type Outcome string

const (
	Applied   Outcome = "applied"
	Duplicate Outcome = "duplicate"
)

// Result tells the worker what happened and whether to hold back the ack.
type Result struct {
	Outcome Outcome
	// SimulateLostAck asks the worker to skip the delete on this delivery,
	// standing in for a worker that commits and then loses its connection.
	SimulateLostAck bool
}

// Apply records one delivery of job id. In a single transaction it
//
//  1. counts the delivery (this also row-locks the job, so concurrent
//     deliveries of the same job run one after another),
//  2. inserts the job ID into the ledger, which has it as its primary key,
//  3. only if that insert added a row, adds the amount to the account total
//     and, with receipts enabled, queues the receipt webhook.
//
// A redelivered message therefore finds its ID already in the ledger and
// changes nothing but the delivery log. Apply is safe to call any number of
// times, from any number of workers.
func (s *Store) Apply(ctx context.Context, id uuid.UUID, receiveCount int) (Result, error) {
	var res Result
	err := s.inTx(ctx, func(q *dbgen.Queries) error {
		job, err := q.CountDelivery(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		res.SimulateLostAck = job.SimulateLostAck

		inserted, err := q.InsertLedger(ctx, id)
		if err != nil {
			return err
		}
		res.Outcome = Duplicate
		if inserted == 1 {
			res.Outcome = Applied
			if err := q.AddToAccountTotal(ctx, dbgen.AddToAccountTotalParams{
				Account: job.Account, TotalCents: job.AmountCents,
			}); err != nil {
				return err
			}
			if err := q.MarkJobDone(ctx, id); err != nil {
				return err
			}
			if s.receipts {
				if err := q.InsertWebhook(ctx, dbgen.InsertWebhookParams{
					JobID: id, Traceparent: ptr(telemetry.Traceparent(ctx)),
				}); err != nil {
					return err
				}
			}
		}
		return q.InsertDelivery(ctx, dbgen.InsertDeliveryParams{
			JobID:        id,
			ReceiveCount: int32(receiveCount), //nolint:gosec // SQS receive counts are small
			Outcome:      string(res.Outcome),
		})
	})
	return res, err
}
