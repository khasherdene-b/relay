-- +goose Up
-- Jobs are the source of truth. A queue message only carries a job ID.
CREATE TABLE jobs (
    id                uuid PRIMARY KEY,
    account           text        NOT NULL CHECK (account ~ '^[a-z0-9_-]{1,64}$'),
    amount_cents      bigint      NOT NULL CHECK (amount_cents > 0),
    simulate_lost_ack boolean     NOT NULL DEFAULT false,
    status            text        NOT NULL DEFAULT 'queued' CHECK (status IN ('queued', 'done')),
    deliveries        integer     NOT NULL DEFAULT 0,
    created_at        timestamptz NOT NULL DEFAULT now(),
    processed_at      timestamptz
);

-- Transactional outbox: written in the same transaction as the job, published
-- to the queue afterwards. Publishing can repeat; the ledger absorbs repeats.
CREATE TABLE outbox (
    id           bigserial   PRIMARY KEY,
    job_id       uuid        NOT NULL REFERENCES jobs (id),
    created_at   timestamptz NOT NULL DEFAULT now(),
    published_at timestamptz
);
CREATE INDEX outbox_unpublished ON outbox (id) WHERE published_at IS NULL;

-- The ledger. Its primary key is the whole idempotency guarantee: a job's
-- effect is applied in the same transaction that inserts its row here.
CREATE TABLE ledger (
    job_id     uuid        PRIMARY KEY REFERENCES jobs (id),
    applied_at timestamptz NOT NULL DEFAULT now()
);

-- The effect being protected: a running total per account.
CREATE TABLE account_totals (
    account     text   PRIMARY KEY,
    total_cents bigint NOT NULL DEFAULT 0,
    jobs        integer NOT NULL DEFAULT 0
);

-- Every delivery the worker saw, and what it did with it.
CREATE TABLE deliveries (
    id            bigserial   PRIMARY KEY,
    job_id        uuid        NOT NULL REFERENCES jobs (id),
    receive_count integer     NOT NULL,
    outcome       text        NOT NULL CHECK (outcome IN ('applied', 'duplicate')),
    received_at   timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX deliveries_job ON deliveries (job_id);

-- +goose Down
DROP TABLE deliveries;
DROP TABLE account_totals;
DROP TABLE ledger;
DROP TABLE outbox;
DROP TABLE jobs;
