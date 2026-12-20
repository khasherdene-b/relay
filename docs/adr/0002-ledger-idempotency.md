# 2. Make the effect idempotent with a ledger primary key

**Status:** accepted

## Context

SQS delivers at least once. A message reappears when the worker crashes,
when its delete fails, or when processing outlasts the visibility timeout.
The outbox can also publish a job twice. The account total must still grow
once per job.

## Decision

The worker applies a delivery in one transaction:

1. `UPDATE jobs SET deliveries = deliveries + 1 ... RETURNING ...`, which
   also row-locks the job, so concurrent deliveries of one job queue up;
2. `INSERT INTO ledger (job_id) ... ON CONFLICT DO NOTHING`;
3. only if that insert added a row: add to `account_totals`, mark the job
   done and queue its receipt.

The message is deleted only after the commit.

## Alternatives considered

- **Check-then-insert in application code**: races between two workers.
- **SQS FIFO deduplication**: a 5-minute window only, lower throughput, and it
  does not cover a redelivery after a lost delete.
- **Redis "seen" set**: a second store that can disagree with PostgreSQL.

## Consequences

- Any number of deliveries, from any number of workers, apply the effect
  once. Tested with 16 concurrent deliveries and with load tests that
  withhold 10% of acknowledgements.
- The guarantee covers only what happens inside the transaction. Calls to
  other systems need their own safeguard ([ADR 3](0003-signed-receipts.md)).
- `ledger` grows by one row per job. It is never pruned: it is the record
  of what was applied.
