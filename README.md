# Relay

Wallet top-ups that are credited **exactly once**, even though the queue
behind them delivers some messages **more than once**.

Amazon SQS guarantees at-least-once delivery. A worker can credit a wallet
and then lose its connection before acknowledging the message, so the
message comes back. A naive worker credits the wallet twice. Relay makes the
second delivery harmless, and sends the wallet app a signed receipt that is
safe to receive twice.

![Relay console: a $40 wallet top-up delivered twice and credited once; the second delivery is ignored as a copy and the receipt goes out on attempt 2](docs/images/console.png)

**Backend:** Go · Gin · PostgreSQL · Amazon SQS · OpenTelemetry · Prometheus
**Console:** Next.js · TypeScript · Tailwind CSS · shadcn/ui

## The use case

A customer tops up their wallet with $40 in a phone app. Behind the button:

1. **The app sends `POST /v1/jobs`** with an `Idempotency-Key`. If the
   network drops and the app retries, the retry returns the same top-up and
   nothing new is queued.
2. **A worker credits the wallet**, then its acknowledgement to the queue is
   lost. About 5 seconds later the queue delivers the same top-up again.
3. **The second delivery is ignored.** The top-up's ID is already in the
   ledger, so the balance does not move.
4. **Relay sends the wallet app a signed receipt.** The first response is
   lost too, so Relay sends it again; the app checks the signature and keeps
   one.

The console shows that journey live. Tick "Drop the worker's first
acknowledgement", press **Top up**, and watch it happen:

| While the queue resends | The receipt the wallet app kept |
| --- | --- |
| ![Journey two seconds after the top-up was accepted: saved with its outbox row, waiting for a worker](docs/images/journey-waiting.png) | ![Receipt for the top-up, sent 2 times and kept once](docs/images/receipt.png) |

## Try it

Needs Docker, plus Go 1.27, `jq` and `uuidgen` for the demo script.

```bash
make stack   # builds and starts everything below (first run pulls images)
make demo    # one top-up through every failure Relay handles, from the command line
```

```
1. POST /v1/jobs            -> HTTP 202
   POST again, same key     -> HTTP 200 (same job, nothing new queued)
2. waiting for the redelivery and the receipt (about 15s)...
   job:      {"status":"done","deliveries":2,"receipt":{"status":"delivered","attempts":2}}
   total:    {"total_cents":1250,"jobs":1}
3. receiver: 1 processed, 1 duplicate ignored
   trace:    http://localhost:16686/trace/52e77e40a42a39ac75ff578ac4d72439
OK: delivered twice, counted once; receipt sent twice, processed once.
```

| Open | What you see |
| --- | --- |
| <http://localhost:3002> | Console: top up a wallet and follow it through each delivery, the balance and the receipt |
| <http://localhost:8080/v1/stats> | The Go API (JSON only) |
| <http://localhost:16686> | Jaeger: one trace per job, across the API, the queue and the worker |
| <http://localhost:3001> | Grafana: throughput, duplicates, backlog, latency |
| <http://localhost:9091/alerts> | Prometheus alert rules |

`make down` stops it; `make clean` also deletes the database.

## How it works

```mermaid
flowchart LR
    U[Browser] --> WEB["relay-web<br/>(Next.js server)"]
    WEB -->|"POST /v1/jobs<br/>Idempotency-Key"| API
    C[Wallet app] -->|"POST /v1/jobs"| API
    subgraph API[relay-api]
        H[Gin handler] -->|"one transaction:<br/>job + outbox row"| PG[(PostgreSQL)]
        P[Outbox publisher] -->|"FOR UPDATE<br/>SKIP LOCKED"| PG
    end
    P -->|"job ID + traceparent"| Q[[SQS job queue]]
    Q -->|"at least once"| W
    Q -.->|"after 5 receives"| DLQ[[Dead-letter queue]]
    subgraph W[relay-worker]
        A["Apply: one transaction<br/>ledger insert ON CONFLICT DO NOTHING<br/>→ total + receipt only if new"]
        D[Receipt dispatcher]
    end
    A --> PG
    D -->|"signed, Idempotency-Key,<br/>retries with backoff"| R[Wallet app endpoint]
```

Every failure along that path, and what happens:

| What goes wrong | What Relay does |
| --- | --- |
| The client times out and retries `POST` | The `Idempotency-Key` becomes the job ID. The retry gets `200` and the same job; nothing new is queued. The same key with a different body gets `409`. |
| The API dies between saving and queueing | Cannot happen: the job and its outbox row commit together, and the publisher sends committed rows. ([ADR 1](docs/adr/0001-transactional-outbox.md)) |
| The publisher sends, then dies before marking the row | The row is sent again. The duplicate is absorbed by the ledger. |
| The worker commits, then loses its acknowledgement | The message reappears. Its job ID is already in the ledger, so nothing changes but the delivery log. ([ADR 2](docs/adr/0002-ledger-idempotency.md)) |
| Two workers hold the same message | The job row lock serialises them; the second finds the ledger row. |
| A job runs longer than the visibility timeout | A heartbeat extends the timeout every half-interval, so no second worker picks it up. |
| A message can never succeed (unknown job, bad body) | It is never acknowledged. After 5 receives SQS moves it to the DLQ, an alert fires, and `relayctl dlq redrive` sends it back once fixed. |
| The customer processes a receipt but the response is lost | The receipt is retried with the same `Idempotency-Key`, and the receiver ignores keys it has seen. ([ADR 3](docs/adr/0003-signed-receipts.md)) |
| Someone forges or replays a receipt | Receivers verify `Relay-Signature`: an HMAC over a timestamp and the body. |

The "Drop the worker's first acknowledgement" option (`simulate_lost_ack`) triggers
both lost-ack cases on demand. It is refused unless
`RELAY_ALLOW_FAULT_INJECTION=true`, and production config refuses that.

## A request, traced

The trace context is saved with the outbox row, sent as an SQS message
attribute, and continued by the worker and the receipt. One trace shows the
whole life of a job, including both deliveries and the slow first receipt:

![Jaeger trace: POST /v1/jobs, then relay.process twice, then relay.receipt with a 2s lost response](docs/images/trace.png)

Logs carry the same `trace_id` and the `request_id`, and every error body
returns the `request_id` too.

![Grafana dashboard: two load-test peaks, duplicates absorbed, receipt backlog draining](docs/images/grafana.png)

## Running it in production

Relay starts in development mode. `RELAY_ENV=production` refuses to start
unless API keys are configured, and refuses fault injection and non-https
receipt URLs. Try it on the local stack before a deploy:

```bash
go run ./cmd/relayctl apikey new      # prints a key for the client and a digest for the server
# put the digest in .env as RELAY_API_KEY_HASHES, then:
docker compose -f docker-compose.yml -f compose.production.yml --profile app up -d
```

| Concern | How |
| --- | --- |
| Auth | `Authorization: Bearer <key>` on `/v1`. Only SHA-256 digests are configured, compared in constant time. |
| Abuse | Token bucket per API key (or IP without auth): `429` with `Retry-After`. |
| Exposure | The Go API serves only `/v1`. Health and metrics are on the separate ops port (`:9090`), never on the public one. The console is a separate app that holds the API key on its server; it has no login of its own, so it belongs behind SSO or a VPN ([ADR 7](docs/adr/0007-nextjs-console.md)). |
| Schema | `relayctl migrate up` runs once before a deploy (Compose runs it as a one-shot `migrate` service). Services never migrate on startup. |
| Health | `/livez` and `/readyz` on the ops port. Each binary has a `-healthcheck` flag, so the distroless image needs no shell. |
| Shutdown | `SIGTERM` stops intake; in-flight deliveries finish and acknowledge within a grace period. |
| Retention | Published outbox rows (7 days) and the delivery log (30 days) are pruned by one worker at a time, under an advisory lock. The ledger is kept. |
| Alerts | [`deploy/observability/alerts.yml`](deploy/observability/alerts.yml): DLQ not empty, outbox backlog, queue backlog, apply errors, slow applies, failing receipts, API 5xx, target down. Each says what to do first. |
| AWS | [`deploy/aws/sqs.yaml`](deploy/aws/sqs.yaml): queues, DLQ, redrive policy and least-privilege policies for the API, the worker and operators. Switching from ElasticMQ is environment only. ([ADR 4](docs/adr/0004-aws-by-environment.md)) |

### Operator commands

```bash
relayctl migrate up | down | status   # schema
relayctl apikey new                   # new client key + server digest
relayctl dlq peek -n 10               # what is stuck, and how often it was tried
relayctl dlq redrive -max 100         # send it back after fixing the cause
```

## API

| Method | Path | |
| --- | --- | --- |
| `POST` | `/v1/jobs` | `{"account": "wallet_aurora", "amount_cents": 1250}`. Optional `Idempotency-Key` (UUID). `202` with `Location`, `200` for a retry. |
| `GET` | `/v1/jobs?limit=25` | Newest jobs with delivery logs and receipt state |
| `GET` | `/v1/jobs/{id}` | One job |
| `GET` | `/v1/accounts/{account}/total` | The protected effect |
| `GET` | `/v1/stats` | Counters |
| `GET` | `/v1/config` | What this server allows, for UIs: `{"fault_injection": false}` |

Errors are [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) problem bodies
with a `request_id`. Receipts are `POST`ed as
`{"type": "job.completed", "job_id", "account", "amount_cents", "completed_at"}`
with `Idempotency-Key`, `Relay-Attempt` and `Relay-Signature` headers; see
[`internal/receiver`](internal/receiver/receiver.go) for a verifying receiver.

## Code tour

Business packages sit at the top of `internal/`. Plumbing they share sits
under `internal/platform/`. Each `main.go` only wires the two together.

```
cmd/
  api/            HTTP API + outbox publisher
  worker/         queue consumer + receipt dispatcher + housekeeping
  relayctl/       operator CLI: migrations, API keys, DLQ
  receiver/       example customer endpoint for receipts
internal/
  jobs/           the core: Create (job + outbox), Apply (ledger), reads
  outbox/         committed jobs -> queue
  worker/         receive -> apply -> acknowledge, with a visibility heartbeat
  webhooks/       receipt signing and the dispatcher
  receiver/       verifying, deduplicating receiver (reference code)
  housekeeping/   retention and backlog gauges
  httpapi/        Gin router, handlers, auth, rate limit
  platform/
    config/       typed env config, grouped, validated at startup
    database/     pool, goose migrations, queries/*.sql, sqlc output (dbgen)
    queue/        Queue interface, SQS client, in-memory fake for tests
    telemetry/    tracing setup and every Prometheus metric
    opsserver/    /livez /readyz /metrics and the -healthcheck probe
    bootstrap/    logging, config, signals, tracing, pool: shared startup
deploy/
  local/          ElasticMQ queues
  aws/            CloudFormation: queues, DLQ, IAM policies
  observability/  Prometheus config, alert rules, Grafana dashboard
docs/adr/         why it is built this way
loadtest/         k6 script + ledger verification
web/              the console (Next.js), see below
```

The console follows the same idea: framework files in `app/`, one feature
slice, and plumbing outside it.

```
web/src/
  app/
    page.tsx              first frame rendered on the server with live data
    api/snapshot/         one polling endpoint: stats + recent top-ups + balance
    api/health/           container healthcheck
  features/console/
    actions.ts            Server Action: validate, then POST /v1/jobs
    lib/journey.ts        which steps a top-up went through (pure, unit tested)
    lib/money.ts          whole cents, never floats (unit tested)
    hooks/use-snapshot.ts polling while the tab is visible
    components/           journey, form, balance, totals, table, receipt dialog
  lib/relay-api.ts        server-only client for the Go API; the key stays here
  components/ui/          shadcn/ui (generated, not edited)
  components/kokonutui/   Kokonut UI receipt printer (vendored)
```

Start reading at [`internal/jobs/apply.go`](internal/jobs/apply.go): the
whole guarantee is that one function and the
[queries](internal/platform/database/queries/jobs.sql) it calls.

## Quality

| | |
| --- | --- |
| Tests | 76, all against real PostgreSQL (a fresh database per test) and real ElasticMQ, race detector on. They include 16 concurrent deliveries of one job, a lost ack end to end, duplicate publishes, trace continuation across the queue, the heartbeat, migrations rolled down and up, signature tampering and replay, auth, rate limits and production config rules. |
| Coverage | 77.1% of hand-written Go code (`make cover`; generated sqlc code excluded) |
| Console | 22 unit tests (Vitest) for the journey logic and money parsing; Biome lint and `tsc` with no errors; production build in CI |
| Lint | golangci-lint v2 with gosec, errorlint, wrapcheck, contextcheck, sqlclosecheck and others: 0 issues |
| Dependencies | `govulncheck`: no known vulnerabilities |
| Tools | sqlc and govulncheck pinned in `go.mod` with the `tool` directive |
| CI | lint, sqlc drift, govulncheck, promtool, race tests, the console's lint, types, tests and build, then the full stack with `make demo`, a console check and a load test ([`ci.yml`](.github/workflows/ci.yml)) |

### Load test

`make loadtest` sends new jobs at a constant rate with k6 (10% with a lost
acknowledgement), then checks that the account total equals exactly the
number of accepted jobs. One run on a laptop (Apple Silicon, Docker Desktop,
3 worker replicas, all jobs on one account):

| Rate | Accepted | Counted | Redeliveries absorbed | API p50 / p95 / p99 |
| --- | --- | --- | --- | --- |
| 500 jobs/s for 60 s | 29,846 | 29,846 | 6,593 | 0.7 / 4.6 / 97 ms |

Receipts finished 68 s after the last job was counted. Every accepted job was
counted exactly once. These are numbers from one local machine, not a
capacity claim. All load is on one account on purpose: that is the
worst case for row-lock contention ([ADR 5](docs/adr/0005-hot-account-rows.md)).

## Configuration

All settings are environment variables, read into one struct in
[`internal/platform/config`](internal/platform/config/config.go). The main
ones:

| Variable | Default | |
| --- | --- | --- |
| `RELAY_ENV` | `development` | `production` refuses unsafe settings |
| `RELAY_DATABASE_URL` | required | |
| `RELAY_QUEUE_URL` / `RELAY_DLQ_URL` | required / optional | DLQ enables the depth gauge and alert |
| `RELAY_VISIBILITY_TIMEOUT` | `30s` | must equal the queue's setting |
| `RELAY_API_KEY_HASHES` | empty | comma-separated SHA-256 digests |
| `RELAY_RATE_LIMIT` / `RELAY_RATE_BURST` | `50` / `100` | per client |
| `RELAY_WORKER_CONCURRENCY` | `4` | messages in parallel per worker |
| `RELAY_WEBHOOK_URL` / `RELAY_WEBHOOK_SECRET` | empty | receipts are off without a URL |
| `RELAY_WEBHOOK_CONCURRENCY` | `16` | receipts in flight per worker |
| `OTEL_EXPORTER_OTLP_ENDPOINT` | empty | tracing is off without it |

The console reads `RELAY_API_URL` (where the Go API is), `RELAY_API_KEY`
(sent as `Bearer`, only from the server) and `RELAY_TRACE_URL` (a link
template with `{trace_id}`). `RELAY_TRACES_URL` and `RELAY_METRICS_URL` add
Traces and Metrics links to its top bar; leave them empty to hide them.

AWS credentials and region use the standard AWS variables; see
[`.env.example`](.env.example) for the switch to real SQS. Never put real
credentials in `.env.example` or in git.

## Limits

- Never run against a real AWS account. ElasticMQ stands in for SQS; IAM,
  SQS limits and network latency are untested ([ADR 4](docs/adr/0004-aws-by-environment.md)).
- Jobs for one busy account serialise on that account's total row
  ([ADR 5](docs/adr/0005-hot-account-rows.md)).
- The example receiver keeps processed keys in memory, so a restart forgets
  them. A real receiver stores them in its own database, in the same
  transaction as its effect.
- There is no deployment target (ECS, Kubernetes) or database backup setup in
  this repo; it ends at a container image and the queue template.
