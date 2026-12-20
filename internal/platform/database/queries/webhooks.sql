-- name: InsertWebhook :exec
INSERT INTO webhooks (job_id, traceparent) VALUES ($1, $2)
ON CONFLICT (job_id) DO NOTHING;

-- name: ClaimDueWebhooks :many
-- Leases due receipts by pushing next_attempt_at forward, so the HTTP call
-- happens outside any transaction and a crashed sender's rows come back
-- when the lease expires.
UPDATE webhooks w
SET next_attempt_at = now() + sqlc.arg(lease_seconds)::int * interval '1 second',
    attempts        = w.attempts + 1
FROM jobs j
WHERE j.id = w.job_id
  AND w.job_id IN (
      SELECT d.job_id FROM webhooks d
      WHERE d.status = 'pending' AND d.next_attempt_at <= now()
      ORDER BY d.next_attempt_at
      LIMIT sqlc.arg(max_rows)
      FOR UPDATE SKIP LOCKED)
RETURNING w.job_id, w.attempts, w.traceparent,
          j.account, j.amount_cents, j.processed_at, j.simulate_lost_ack;

-- name: MarkWebhookDelivered :exec
UPDATE webhooks SET status = 'delivered', delivered_at = now(), last_error = NULL
WHERE job_id = $1;

-- name: ScheduleWebhookRetry :exec
UPDATE webhooks
SET next_attempt_at = now() + sqlc.arg(delay_seconds)::int * interval '1 second',
    last_error      = sqlc.arg(last_error)
WHERE job_id = sqlc.arg(job_id);

-- name: MarkWebhookFailed :exec
UPDATE webhooks SET status = 'failed', last_error = sqlc.arg(last_error)
WHERE job_id = sqlc.arg(job_id);
