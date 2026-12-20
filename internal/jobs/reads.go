package jobs

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Total is one account's running total: the effect Relay protects.
type Total struct {
	Account    string `json:"account"`
	TotalCents int64  `json:"total_cents"`
	Jobs       int    `json:"jobs"`
}

func (s *Store) AccountTotal(ctx context.Context, account string) (Total, error) {
	row, err := s.q.GetAccountTotal(ctx, account)
	if errors.Is(err, pgx.ErrNoRows) {
		return Total{Account: account}, nil
	}
	return Total{Account: account, TotalCents: row.TotalCents, Jobs: int(row.Jobs)}, err
}

// Stats are the counters shown in the console and the portfolio explainer.
type Stats struct {
	Jobs              int `json:"jobs"`
	Applied           int `json:"applied"`
	Deliveries        int `json:"deliveries"`
	DuplicatesSkipped int `json:"duplicates_skipped"`
	OutboxPending     int `json:"outbox_pending"`
	ReceiptsDelivered int `json:"receipts_delivered"`
	ReceiptsPending   int `json:"receipts_pending"`
	ReceiptsFailed    int `json:"receipts_failed"`
}

func (s *Store) Stats(ctx context.Context) (Stats, error) {
	r, err := s.q.GetStats(ctx)
	return Stats{
		Jobs: int(r.Jobs), Applied: int(r.Applied), Deliveries: int(r.Deliveries),
		DuplicatesSkipped: int(r.DuplicatesSkipped), OutboxPending: int(r.OutboxPending),
		ReceiptsDelivered: int(r.ReceiptsDelivered), ReceiptsPending: int(r.ReceiptsPending),
		ReceiptsFailed: int(r.ReceiptsFailed),
	}, err
}

// Delivery is one row of the delivery log.
type Delivery struct {
	ReceiveCount int       `json:"receive_count"`
	Outcome      string    `json:"outcome"` // applied | duplicate
	ReceivedAt   time.Time `json:"received_at"`
}

// Receipt is the state of a job's receipt webhook.
type Receipt struct {
	Status   string `json:"status"` // pending | delivered | failed
	Attempts int    `json:"attempts"`
}

// JobDetail is a job with its delivery log and receipt, for the console.
type JobDetail struct {
	Job
	DeliveryLog []Delivery `json:"delivery_log"`
	Receipt     *Receipt   `json:"receipt"`
}

// Recent returns the newest jobs, newest first, with delivery logs and
// receipts: one query for the jobs, one for all their deliveries.
func (s *Store) Recent(ctx context.Context, limit int) ([]JobDetail, error) {
	rows, err := s.q.ListRecentJobs(ctx, int32(min(max(limit, 1), 100))) //nolint:gosec // clamped
	if err != nil {
		return nil, err
	}
	out := make([]JobDetail, len(rows))
	ids := make([]uuid.UUID, len(rows))
	index := make(map[uuid.UUID]int, len(rows))
	for i, r := range rows {
		out[i] = JobDetail{
			Job: Job{
				ID: r.ID, Account: r.Account, AmountCents: r.AmountCents,
				SimulateLostAck: r.SimulateLostAck, Status: r.Status, Deliveries: int(r.Deliveries),
				TraceID: deref(r.TraceID), CreatedAt: r.CreatedAt, ProcessedAt: r.ProcessedAt,
			},
			DeliveryLog: []Delivery{},
		}
		if r.ReceiptStatus != nil {
			out[i].Receipt = &Receipt{Status: *r.ReceiptStatus, Attempts: int(deref(r.ReceiptAttempts))}
		}
		ids[i], index[r.ID] = r.ID, i
	}
	if len(ids) == 0 {
		return out, nil
	}
	deliveries, err := s.q.ListDeliveriesForJobs(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, d := range deliveries {
		i := index[d.JobID]
		out[i].DeliveryLog = append(out[i].DeliveryLog, Delivery{
			ReceiveCount: int(d.ReceiveCount), Outcome: d.Outcome, ReceivedAt: d.ReceivedAt,
		})
	}
	return out, nil
}
