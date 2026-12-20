# 1. Publish jobs through a transactional outbox

**Status:** accepted

## Context

`POST /v1/jobs` must save the job and put it on the queue. Doing both in the
request is a dual write: if the process dies after the insert and before the
send, the job is saved but never processed. Sending first has the opposite
failure, a queued job with no row.

## Decision

The request inserts the job and an `outbox` row in **one transaction**. A
publisher loop in the API process reads unpublished rows with
`FOR UPDATE SKIP LOCKED`, sends them with `SendMessageBatch`, and marks them
published in the same transaction. The message carries only the job ID; the
worker reads the job itself from PostgreSQL.

## Consequences

- A committed job always reaches the queue, eventually. No gaps.
- If the publisher crashes after sending but before committing, the rows are
  sent again: duplicates are possible, so the consumer must be idempotent
  ([ADR 2](0002-ledger-idempotency.md)).
- Several API replicas can publish at once; `SKIP LOCKED` splits the backlog.
- Latency from commit to queue is up to `RELAY_PUBLISH_INTERVAL` when idle
  (500 ms by default), and near zero under load because the loop drains
  without sleeping.
- Published rows are deleted after `RELAY_RETAIN_OUTBOX` by housekeeping.
