// k6 load test: a constant arrival rate of new jobs, 10% of them with the
// first acknowledgement lost. `make loadtest` runs it and then checks that
// the account total equals exactly the number of accepted jobs.
import http from "k6/http";
import { check } from "k6";

const BASE = __ENV.BASE_URL || "http://api:8080";
const ACCOUNT = __ENV.ACCOUNT || "k6_load";

export const options = {
  scenarios: {
    jobs: {
      executor: "constant-arrival-rate",
      rate: Number(__ENV.RATE || 200),
      timeUnit: "1s",
      duration: __ENV.DURATION || "30s",
      preAllocatedVUs: 50,
      maxVUs: 300,
    },
  },
  summaryTrendStats: ["med", "p(95)", "p(99)", "max"],
  thresholds: {
    http_req_failed: ["rate<0.01"],
    http_req_duration: ["p(95)<100", "p(99)<250"],
    checks: ["rate>0.99"],
  },
};

export default function () {
  const res = http.post(
    `${BASE}/v1/jobs`,
    JSON.stringify({ account: ACCOUNT, amount_cents: 100, simulate_lost_ack: Math.random() < 0.1 }),
    { headers: { "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() } },
  );
  check(res, { "accepted (202)": (r) => r.status === 202 });
}

export function handleSummary(data) {
  const m = data.metrics;
  const out = {
    accepted: m.checks.values.passes,
    rejected: m.checks.values.fails,
    rps: m.http_reqs.values.rate,
    p50_ms: m.http_req_duration.values.med,
    p95_ms: m.http_req_duration.values["p(95)"],
    p99_ms: m.http_req_duration.values["p(99)"],
  };
  return { "/results/summary.json": JSON.stringify(out, null, 2), stdout: JSON.stringify(out, null, 2) + "\n" };
}
