# 7. A separate Next.js console that calls the API from its server

**Status:** accepted

## Context

The first console was plain HTML and JavaScript embedded in the Go binary.
It was small, but every UI change meant rebuilding the API, the browser held
the API key, and there was no component system or typed UI code.

## Decision

The console is its own app in [`web/`](../../web), in the same repository:

- **Next.js App Router, TypeScript, Tailwind CSS 4, shadcn/ui.** The first
  frame is rendered on the server with live data. The browser then polls one
  Route Handler, `/api/snapshot`, which fetches stats, recent top-ups and a
  balance from the Go API in parallel.
- **Backend for frontend.** Only the Next.js server talks to the Go API
  ([`web/src/lib/relay-api.ts`](../../web/src/lib/relay-api.ts), marked
  `server-only`). The API key lives in its environment, never in the browser.
  Top-ups go through a Server Action that validates input again, because a
  Server Action is a public endpoint.
- **The Go API serves only `/v1`.** It gained `GET /v1/config` so the
  console knows whether fault injection is allowed.
- **One repository.** An API change and the UI that uses it land in one
  commit, one CI run and one README.

## Consequences

- Two runtimes to build and run. Compose builds both, and CI has a `web`
  job (lint, types, unit tests, build) next to the Go jobs.
- The console has no login of its own. Anyone who can reach it can top up
  wallets with the server's key. In production it belongs behind the
  operator's SSO or VPN, like Grafana.
- The journey's logic (which steps a top-up went through, the verdict) is
  plain TypeScript in `lib/` with unit tests. Components only draw it.
