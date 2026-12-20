// Turns one top-up into the steps it went through, plus what it waits for.
// Pure functions: the journey component only draws what these return.
import type { Job, Receipt } from "../types";
import { formatCents } from "./money";

export type StopKind = "accepted" | "applied" | "duplicate" | "waiting" | "receipt";

export type Stop = {
  kind: StopKind;
  title: string;
  detail: string;
  /** Seconds after the top-up was accepted, like "+5.3 s". */
  offset?: string;
  receipt?: Receipt["status"];
};

const since = (from: string, to: string) => `+${((Date.parse(to) - Date.parse(from)) / 1000).toFixed(1)} s`;

const times = (n: number) => `${n} ${n === 1 ? "time" : "times"}`;

function receiptStop(receipt: Receipt): Stop {
  const stop: Stop = { kind: "receipt", title: "Receipt", detail: "", receipt: receipt.status };
  if (receipt.status === "delivered") {
    stop.detail = receipt.attempts > 1 ? `Sent on attempt ${receipt.attempts}` : "Sent to the wallet app";
  } else if (receipt.status === "failed") {
    stop.detail = `Gave up after ${receipt.attempts} attempts`;
  } else {
    stop.detail = receipt.attempts > 0 ? `Attempt ${receipt.attempts} failed, retrying` : "Waiting to send";
  }
  return stop;
}

export function stops(job: Job): Stop[] {
  const list: Stop[] = [
    { kind: "accepted", title: "Accepted", detail: "Saved with its outbox row", offset: "+0.0 s" },
  ];
  for (const d of job.delivery_log) {
    const offset = since(job.created_at, d.received_at);
    list.push(
      d.outcome === "applied"
        ? { kind: "applied", title: `Delivery ${d.receive_count}`, detail: "Credited the wallet", offset }
        : {
            kind: "duplicate",
            title: `Delivery ${d.receive_count}`,
            detail: "Copy ignored: already in the ledger",
            offset,
          },
    );
  }
  if (job.delivery_log.length === 0) {
    list.push({ kind: "waiting", title: "Delivery 1", detail: "Waiting for a worker" });
  } else if (job.simulate_lost_ack && job.delivery_log.length === 1) {
    list.push({
      kind: "waiting",
      title: "Delivery 2",
      detail: "Acknowledgement dropped, the queue will resend",
    });
  }
  if (job.receipt) list.push(receiptStop(job.receipt));
  return list;
}

/** How the line after a stop is drawn: by what comes next. */
export function connector(next: Stop | undefined): StopKind | undefined {
  if (!next) return undefined;
  if (next.kind === "receipt" && next.receipt !== "delivered") return "waiting";
  return next.kind;
}

export function verdict(job: Job): string {
  if (job.status !== "done") return "";
  const n = job.delivery_log.length;
  const parts = [`Delivered ${times(n)}, credited once.`];
  if (n > 1) parts.push(`The balance moved by ${formatCents(job.amount_cents)} one time.`);
  if (job.receipt?.status === "delivered" && job.receipt.attempts > 1) {
    parts.push(`The receipt went out ${times(job.receipt.attempts)}; the wallet app kept one.`);
  }
  return parts.join(" ");
}
