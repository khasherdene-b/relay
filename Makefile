# Reads .env when present (`make env` creates it).
ifneq (,$(wildcard .env))
include .env
export
endif

COMPOSE := docker compose --profile app
.DEFAULT_GOAL := help
.PHONY: help env up stack down clean generate fmt lint vuln test cover web-check check run-api run-web run-worker demo loadtest logs

help: ## list targets
	@grep -hE '^[a-z-]+:.*## ' $(firstword $(MAKEFILE_LIST)) | awk -F':.*## ' '{printf "  %-11s %s\n", $$1, $$2}'

# --- environment ---------------------------------------------------------
env: ## create .env with random local secrets
	@test -f .env || { sed -e "s/<local-dev-password>/$$(openssl rand -hex 16)/g" \
	  -e "s/<local-webhook-secret>/$$(openssl rand -hex 32)/g" .env.example > .env && echo "wrote .env"; }

up: env ## start postgres + elasticmq (enough for tests)
	docker compose up -d --wait postgres elasticmq

stack: env ## build and run everything: api, worker, web, receiver, jaeger, prometheus, grafana
	$(COMPOSE) up -d --build --wait

down: ## stop everything (keeps the database volume)
	$(COMPOSE) down

clean: ## stop everything and delete the database volume
	$(COMPOSE) down -v

# --- code ----------------------------------------------------------------
generate: ## regenerate sqlc code from internal/platform/database/queries
	go tool sqlc generate

fmt: ## gofumpt + goimports
	golangci-lint fmt ./...

lint: ## golangci-lint and a check that generated code is current
	golangci-lint run ./...
	go tool sqlc diff
	go tool sqlc vet

vuln: ## known vulnerabilities in dependencies
	go tool govulncheck ./...

test: ## all tests with the race detector (needs `make up`)
	go test -race -count=1 ./...

cover: ## coverage of hand-written code (excludes generated sqlc code and test helpers)
	go test -count=1 -coverpkg=$$(go list ./internal/... | grep -vE 'dbgen|dbtest|queuetest' | paste -sd, -) \
	  -coverprofile=coverage.out ./... >/dev/null && go tool cover -func=coverage.out | tail -1

web-check: ## lint, type-check, test and build the Next.js console
	cd web && pnpm install --frozen-lockfile && pnpm lint && pnpm type-check && pnpm test && pnpm build

check: lint vuln test web-check ## what CI runs

# --- running -------------------------------------------------------------
run-api: ## run the API on the host against `make up`
	RELAY_ALLOW_FAULT_INJECTION=true go run ./cmd/api

run-web: ## run the console with hot reload on :3002 against the API on :8080
	cd web && RELAY_TRACE_URL='http://localhost:16686/trace/{trace_id}' pnpm dev

run-worker: ## run the worker on the host
	go run ./cmd/worker

demo: ## the full story: retry, lost ack, lost receipt response
	./scripts/demo.sh

loadtest: ## k6 at RATE jobs/s for DURATION, then verify the ledger
	./loadtest/run.sh

logs: ## follow api, worker, receiver and web logs
	$(COMPOSE) logs -f api worker receiver web
