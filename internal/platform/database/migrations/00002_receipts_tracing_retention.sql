-- +goose Up

-- W3C trace context, so one trace follows a job across the queue.
ALTER TABLE jobs   ADD COLUMN trace_id    text;
ALTER TABLE outbox ADD COLUMN traceparent text;

-- One receipt webhook per counted job. The primary key makes creating it
-- exactly-once (it is inserted in the ledger transaction); sending it is
-- at-least-once, so the receiver dedupes on the Idempotency-Key header.
CREATE TABLE webhooks (
    job_id          uuid        PRIMARY KEY REFERENCES jobs (id),
    status          text        NOT NULL DEFAULT 'pending'
                                CHECK (status IN ('pending', 'delivered', 'failed')),
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    last_error      text,
    traceparent     text,
    created_at      timestamptz NOT NULL DEFAULT now(),
    delivered_at    timestamptz
);
CREATE INDEX webhooks_due ON webhooks (next_attempt_at) WHERE status = 'pending';

-- Retention deletes by age.
CREATE INDEX outbox_published_at    ON outbox (published_at) WHERE published_at IS NOT NULL;
CREATE INDEX deliveries_received_at ON deliveries (received_at);

-- +goose Down
DROP INDEX deliveries_received_at;
DROP INDEX outbox_published_at;
DROP TABLE webhooks;
ALTER TABLE outbox DROP COLUMN traceparent;
ALTER TABLE jobs   DROP COLUMN trace_id;
