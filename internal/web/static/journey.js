// Turns one top-up into the steps it went through, then draws them as a rail.
// Built with DOM APIs (no innerHTML: data stays data).
import { el, formatCents } from "./render.js";

const since = (from, to) => `+${((new Date(to) - new Date(from)) / 1000).toFixed(1)} s`;
const times = (n) => `${n} ${n === 1 ? "time" : "times"}`;

function receiptStop(receipt) {
  if (!receipt) return null;
  const stop = { kind: "receipt", state: receipt.status, title: "Receipt" };
  if (receipt.status === "delivered")
    stop.detail = receipt.attempts > 1 ? `Sent on attempt ${receipt.attempts}` : "Sent to the wallet app";
  else if (receipt.status === "failed") stop.detail = `Gave up after ${receipt.attempts} attempts`;
  else stop.detail = receipt.attempts > 0 ? `Attempt ${receipt.attempts} failed, retrying` : "Waiting to send";
  return stop;
}

// stops lists what happened to a job, in order, plus what it is waiting for.
export function stops(job) {
  const list = [{ kind: "accepted", title: "Accepted", detail: "Saved with its outbox row", time: since(job.created_at, job.created_at) }];
  for (const d of job.delivery_log) {
    list.push(d.outcome === "applied"
      ? { kind: "applied", title: `Delivery ${d.receive_count}`, detail: "Credited the wallet", time: since(job.created_at, d.received_at) }
      : { kind: "duplicate", title: `Delivery ${d.receive_count}`, detail: "Copy ignored: already in the ledger", time: since(job.created_at, d.received_at) });
  }
  if (job.delivery_log.length === 0) list.push({ kind: "waiting", title: "Delivery 1", detail: "Waiting for a worker" });
  else if (job.simulate_lost_ack && job.delivery_log.length === 1)
    list.push({ kind: "waiting", title: "Delivery 2", detail: "Acknowledgement dropped, the queue will resend" });
  const receipt = receiptStop(job.receipt);
  if (receipt) list.push(receipt);
  return list;
}

export function verdict(job) {
  const n = job.delivery_log.length;
  if (job.status !== "done") return "";
  const parts = [`Delivered ${times(n)}, credited once.`];
  if (n > 1) parts.push(`The balance moved by ${formatCents(job.amount_cents)} one time.`);
  if (job.receipt?.status === "delivered" && job.receipt.attempts > 1)
    parts.push(`The receipt went out ${times(job.receipt.attempts)}; the wallet app kept one.`);
  return parts.join(" ");
}

const drawn = new Map(); // job id -> stops already on screen

export function renderJourney(job, { traceURL, animate }) {
  const $ = (id) => document.getElementById(id);
  if (!job) return;
  const list = stops(job);
  const seen = drawn.get(job.id) ?? (animate ? 0 : list.length);
  drawn.set(job.id, list.length);

  const created = new Date(job.created_at).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit" });
  $("journey-title").replaceChildren(
    `${formatCents(job.amount_cents)} to ${job.account}`,
    el("small", { textContent: `Top-up ${job.id.slice(0, 8)}, accepted at ${created}` }),
  );
  $("rail").replaceChildren(...list.map((s, i) => {
    const li = el("li", { className: `stop ${s.kind}${i >= seen ? " new" : ""}` },
      el("span", { className: "mark", ariaHidden: "true" }),
      el("strong", { textContent: s.title }),
      el("span", { className: "detail", textContent: s.detail }));
    if (s.time) li.append(el("time", { textContent: s.time }));
    if (s.state) li.dataset.state = s.state;
    const next = list[i + 1];
    if (next) li.dataset.next = next.kind === "receipt" && next.state !== "delivered" ? "waiting" : next.kind;
    return li;
  }));
  $("journey-verdict").textContent = verdict(job);

  const trace = $("journey-trace");
  trace.hidden = !(traceURL && job.trace_id);
  if (!trace.hidden) trace.href = traceURL.replace("{trace_id}", job.trace_id);
}
