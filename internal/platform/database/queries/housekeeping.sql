-- name: TryHousekeepingLock :one
-- Transaction-scoped, so only one worker replica sweeps at a time.
SELECT pg_try_advisory_xact_lock(7301443);

-- name: DeletePublishedOutboxBefore :execrows
DELETE FROM outbox WHERE published_at < sqlc.arg(cutoff);

-- name: DeleteDeliveriesBefore :execrows
DELETE FROM deliveries WHERE received_at < sqlc.arg(cutoff);
