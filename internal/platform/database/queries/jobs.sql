-- name: InsertJob :execrows
-- Returns 0 when the id already exists (an idempotent retry).
INSERT INTO jobs (id, account, amount_cents, simulate_lost_ack, trace_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (id) DO NOTHING;

-- name: GetJob :one
SELECT * FROM jobs WHERE id = $1;

-- name: ListRecentJobs :many
SELECT j.*, w.status AS receipt_status, w.attempts AS receipt_attempts
FROM jobs j
LEFT JOIN webhooks w ON w.job_id = j.id
ORDER BY j.created_at DESC, j.id
LIMIT $1;

-- name: CountDelivery :one
-- Also row-locks the job, serialising concurrent deliveries of one job.
UPDATE jobs SET deliveries = deliveries + 1
WHERE id = $1
RETURNING account, amount_cents, simulate_lost_ack;

-- name: InsertLedger :execrows
-- The idempotency guard: 1 row on the first delivery, 0 on every repeat.
INSERT INTO ledger (job_id) VALUES ($1)
ON CONFLICT (job_id) DO NOTHING;

-- name: AddToAccountTotal :exec
INSERT INTO account_totals (account, total_cents, jobs)
VALUES ($1, $2, 1)
ON CONFLICT (account) DO UPDATE
SET total_cents = account_totals.total_cents + EXCLUDED.total_cents,
    jobs        = account_totals.jobs + 1;

-- name: MarkJobDone :exec
UPDATE jobs SET status = 'done', processed_at = now() WHERE id = $1;

-- name: InsertDelivery :exec
INSERT INTO deliveries (job_id, receive_count, outcome) VALUES ($1, $2, $3);

-- name: ListDeliveriesForJobs :many
SELECT job_id, receive_count, outcome, received_at
FROM deliveries
WHERE job_id = ANY(sqlc.arg(job_ids)::uuid[])
ORDER BY job_id, id;

-- name: GetAccountTotal :one
SELECT * FROM account_totals WHERE account = $1;

-- name: GetStats :one
SELECT
    (SELECT count(*) FROM jobs)::int                                   AS jobs,
    (SELECT count(*) FROM ledger)::int                                 AS applied,
    (SELECT count(*) FROM deliveries)::int                             AS deliveries,
    (SELECT count(*) FROM deliveries WHERE outcome = 'duplicate')::int AS duplicates_skipped,
    (SELECT count(*) FROM outbox WHERE published_at IS NULL)::int      AS outbox_pending,
    (SELECT count(*) FROM webhooks WHERE status = 'delivered')::int    AS receipts_delivered,
    (SELECT count(*) FROM webhooks WHERE status = 'pending')::int      AS receipts_pending,
    (SELECT count(*) FROM webhooks WHERE status = 'failed')::int       AS receipts_failed;
