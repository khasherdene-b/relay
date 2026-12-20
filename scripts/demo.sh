#!/usr/bin/env bash
# The whole story against a running stack (`make stack`), in one job:
#   1. the client retries its POST       -> same job, nothing new queued
#   2. the worker loses its first ack    -> delivered twice, counted once
#   3. the receipt's response is lost    -> sent twice, processed once
# Needs curl and jq.
set -euo pipefail
API=${RELAY_API:-http://localhost:8080}
RECEIVER=${RELAY_RECEIVER:-http://localhost:8081}
ACCOUNT="demo_$(date +%s)"
KEY=$(uuidgen | tr '[:upper:]' '[:lower:]')
BODY="{\"account\":\"$ACCOUNT\",\"amount_cents\":1250,\"simulate_lost_ack\":true}"

post() {
  curl -fsS -o /dev/null -w '%{http_code}' -X POST "$API/v1/jobs" \
    -H 'Content-Type: application/json' -H "Idempotency-Key: $KEY" -d "$BODY"
}
stat() { curl -fsS "$RECEIVER/stats" | jq ".$1"; }

processed_before=$(stat processed)
duplicates_before=$(stat duplicates_ignored)

echo "1. POST /v1/jobs            -> HTTP $(post)"
echo "   POST again, same key     -> HTTP $(post) (same job, nothing new queued)"

echo "2. waiting for the redelivery and the receipt (about 15s)..."
job="{}"
for _ in $(seq 1 40); do
  job=$(curl -fsS "$API/v1/jobs?limit=25" | jq --arg id "$KEY" '.[] | select(.id == $id)')
  if [ "$(jq -r '.receipt.status // ""' <<<"$job")" = delivered ] && [ "$(jq .deliveries <<<"$job")" -ge 2 ]; then
    break
  fi
  sleep 1
done
total=$(curl -fsS "$API/v1/accounts/$ACCOUNT/total")
processed=$(($(stat processed) - processed_before))
duplicates=$(($(stat duplicates_ignored) - duplicates_before))

echo "   job:      $(jq -c '{status, deliveries, receipt}' <<<"$job")"
echo "   total:    $(jq -c '{total_cents, jobs}' <<<"$total")"
echo "3. receiver: $processed processed, $duplicates duplicate ignored"
trace=$(jq -r '.trace_id // empty' <<<"$job")
if [ -n "$trace" ]; then echo "   trace:    http://localhost:16686/trace/$trace"; fi

if [ "$(jq .deliveries <<<"$job")" -eq 2 ] && [ "$(jq .total_cents <<<"$total")" -eq 1250 ] &&
  [ "$(jq .receipt.attempts <<<"$job")" -eq 2 ] && [ "$processed" -eq 1 ] && [ "$duplicates" -eq 1 ]; then
  echo "OK: delivered twice, counted once; receipt sent twice, processed once."
else
  echo "UNEXPECTED: see 'make logs'" >&2
  exit 1
fi
