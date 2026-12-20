// Shapes of Relay's /v1 JSON, as the Go API returns them.

export type Delivery = {
  receive_count: number;
  outcome: "applied" | "duplicate";
  received_at: string;
};

export type Receipt = {
  status: "pending" | "delivered" | "failed";
  attempts: number;
};

export type Job = {
  id: string;
  account: string;
  amount_cents: number;
  simulate_lost_ack: boolean;
  status: "queued" | "done";
  deliveries: number;
  trace_id?: string;
  created_at: string;
  processed_at: string | null;
  delivery_log: Delivery[];
  receipt: Receipt | null;
};

export type Stats = {
  jobs: number;
  applied: number;
  deliveries: number;
  duplicates_skipped: number;
  outbox_pending: number;
  receipts_delivered: number;
  receipts_pending: number;
  receipts_failed: number;
};

export type Total = { account: string; total_cents: number; jobs: number };

/** Everything the console shows, fetched together once a second. */
export type Snapshot = { stats: Stats; jobs: Job[]; total: Total };

export type ServerConfig = { fault_injection: boolean };

export type TopUpInput = {
  account: string;
  amountCents: number;
  dropFirstAck: boolean;
};

export type TopUpResult = { ok: true; jobId: string; replayed: boolean } | { ok: false; error: string };
