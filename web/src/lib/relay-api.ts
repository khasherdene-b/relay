// Server-side client for Relay's Go API. The API key stays on the server:
// the browser only talks to this Next.js app.
import "server-only";

import type { Job, ServerConfig, Snapshot, Stats, Total } from "@/features/console/types";

const baseURL = process.env.RELAY_API_URL ?? "http://localhost:8080";
const apiKey = process.env.RELAY_API_KEY ?? "";

/** Link template for a job's trace; {trace_id} is replaced. */
export const traceURL = process.env.RELAY_TRACE_URL ?? "";

export class RelayError extends Error {
  constructor(
    readonly status: number,
    message: string,
  ) {
    super(message);
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<{ status: number; data: T }> {
  const headers = new Headers(init.headers);
  if (apiKey) headers.set("Authorization", `Bearer ${apiKey}`);
  let res: Response;
  try {
    res = await fetch(`${baseURL}${path}`, {
      ...init,
      headers,
      cache: "no-store",
      signal: AbortSignal.timeout(5000),
    });
  } catch {
    throw new RelayError(503, "The Relay API is not reachable.");
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    // Errors are RFC 9457 problem details with a human-readable `detail`.
    throw new RelayError(res.status, data.detail ?? `The Relay API answered ${res.status}.`);
  }
  return { status: res.status, data: data as T };
}

const get = async <T>(path: string) => (await request<T>(path)).data;

export async function getSnapshot(account: string): Promise<Snapshot> {
  const [stats, jobs, total] = await Promise.all([
    get<Stats>("/v1/stats"),
    get<Job[]>("/v1/jobs?limit=25"),
    get<Total>(`/v1/accounts/${encodeURIComponent(account)}/total`),
  ]);
  return { stats, jobs, total };
}

export const getConfig = () => get<ServerConfig>("/v1/config");

/** 202 queues a new job; 200 means the same key returned the existing one. */
export async function createJob(
  idempotencyKey: string,
  body: { account: string; amount_cents: number; simulate_lost_ack: boolean },
): Promise<{ job: Job; replayed: boolean }> {
  const { status, data } = await request<Job>("/v1/jobs", {
    method: "POST",
    headers: {
      "Content-Type": "application/json",
      "Idempotency-Key": idempotencyKey,
    },
    body: JSON.stringify(body),
  });
  return { job: data, replayed: status === 200 };
}
