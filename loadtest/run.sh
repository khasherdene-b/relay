#!/usr/bin/env bash
# Runs the k6 load test against the running stack, waits for the workers to
# drain, then checks the ledger: total == accepted jobs x 100 cents.
set -euo pipefail
cd "$(dirname "$0")"
RATE=${RATE:-200}
DURATION=${DURATION:-30s}
ACCOUNT="k6_$(date +%s)"
mkdir -p results

# Run as the calling user so k6 can write results/ on Linux bind mounts too.
docker run --rm --user "$(id -u):$(id -g)" --network relay_default \
  -v "$PWD:/scripts:ro" -v "$PWD/results:/results" \
  -e RATE="$RATE" -e DURATION="$DURATION" -e ACCOUNT="$ACCOUNT" \
  grafana/k6:2.4.0 run --quiet /scripts/jobs.js

accepted=$(jq .accepted results/summary.json)
echo "waiting for $accepted jobs to be applied..."
for _ in $(seq 1 120); do
  jobs=$(curl -fsS "localhost:8080/v1/accounts/$ACCOUNT/total" | jq .jobs)
  if [ "$jobs" -ge "$accepted" ]; then break; fi
  sleep 1
done

total=$(curl -fsS "localhost:8080/v1/accounts/$ACCOUNT/total")
expected_cents=$((accepted * 100))
echo "ledger: $total"
if [ "$(jq .jobs <<<"$total")" -eq "$accepted" ] && [ "$(jq .total_cents <<<"$total")" -eq "$expected_cents" ]; then
  echo "OK: $accepted accepted jobs, each counted exactly once."
else
  echo "MISMATCH: accepted=$accepted ledger=$total" >&2
  exit 1
fi
