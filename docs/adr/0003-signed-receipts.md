# 3. Send receipts at least once, signed, with an idempotency key

**Status:** accepted

## Context

When a job counts, the customer's system is notified by webhook. An HTTP call
cannot join the database transaction, so it cannot be exactly once: the
customer may process the receipt and the response may still be lost.

## Decision

- The receipt row is created **inside the ledger transaction**, so it exists
  exactly once per counted job.
- A dispatcher leases due rows by pushing `next_attempt_at` forward, then
  sends **outside any transaction**. A crashed sender's lease simply expires.
- Every attempt carries `Idempotency-Key: <job id>` (identical on retries)
  and `Relay-Signature: t=<unix>,v1=<HMAC-SHA256(secret, t.body)>`. The
  timestamp is signed, so captured requests cannot be replayed later.
- 2xx is success. 408, 429 and 5xx are retried with exponential backoff from
  2 s, capped at 5 minutes, with ±20% jitter, up to
  `RELAY_WEBHOOK_MAX_ATTEMPTS`. Other 4xx answers fail at once: retrying
  cannot fix a request the receiver rejected.
- Up to `RELAY_WEBHOOK_CONCURRENCY` receipts are in flight per worker, and a
  new one is leased as soon as a slot frees, so one slow customer response
  holds one slot rather than a batch.

`internal/receiver` is a reference receiver: it verifies the signature and
processes each key once.

## Consequences

- Receivers must dedupe on `Idempotency-Key`, as payment APIs require.
- Failed receipts stay in `webhooks` with `last_error` for inspection.
- A load test showed why concurrency matters: sending one at a time, receipts
  drained at about 85/s; with the slot pool, about 510/s on a laptop.
