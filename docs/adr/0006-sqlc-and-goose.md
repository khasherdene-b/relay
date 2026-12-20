# 6. Write SQL in .sql files, generate Go with sqlc, migrate with goose

**Status:** accepted

## Context

The correctness of Relay rests on specific SQL: `ON CONFLICT DO NOTHING`,
`FOR UPDATE SKIP LOCKED`, row locks, advisory locks. An ORM would hide it;
SQL strings in Go are unchecked until runtime.

## Decision

- Every statement lives in `internal/platform/database/queries/*.sql`.
  `go tool sqlc generate` turns them into typed Go in `dbgen`, checked
  against the schema at generation time. CI fails if the generated code is
  stale (`sqlc diff`).
- The schema lives in goose migrations with up and down sections. A test
  rolls all migrations down and up again. In deployments `relayctl migrate up`
  runs once before the services start; services never migrate on startup.
- Applied migrations are never edited; changes go in a new file.

## Consequences

- Reviewers read the real SQL, in one place.
- Adding a query is: write SQL, run `make generate`, call the method.
