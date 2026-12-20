-- name: InsertOutbox :exec
INSERT INTO outbox (job_id, traceparent) VALUES ($1, $2);

-- name: LockUnpublished :many
-- SKIP LOCKED lets several publishers share the backlog.
SELECT id, job_id, traceparent FROM outbox
WHERE published_at IS NULL
ORDER BY id
LIMIT $1
FOR UPDATE SKIP LOCKED;

-- name: MarkPublished :exec
UPDATE outbox SET published_at = now() WHERE id = ANY(sqlc.arg(ids)::bigint[]);
