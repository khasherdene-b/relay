// Builds one ledger row with DOM APIs (no innerHTML: data stays data).
const money = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" });
export const formatCents = (cents) => money.format(cents / 100);

const STAMP_TITLES = { applied: "counted", duplicate: "skipped: already in the ledger", waiting: "waiting" };

function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

function stamp(kind, isNew, receiveCount) {
  return el("span", {
    className: `stamp ${kind}${isNew ? " new" : ""}`,
    title: receiveCount ? `Delivery ${receiveCount}: ${STAMP_TITLES[kind]}` : STAMP_TITLES[kind],
  });
}

function receiptText(receipt) {
  if (!receipt) return { text: "–", tone: "" };
  if (receipt.status === "delivered")
    return { text: receipt.attempts > 1 ? `Sent on attempt ${receipt.attempts}` : "Sent", tone: "delivered" };
  if (receipt.status === "failed") return { text: "Failed", tone: "failed" };
  return { text: receipt.attempts > 0 ? `Retrying (${receipt.attempts})` : "Queued", tone: "" };
}

// row renders a job. `drawn` is how many stamps were already on screen, so
// only new deliveries animate; undefined means the row itself is new.
export function row(job, { drawn, animate, traceURL }) {
  const id = el("code", { textContent: job.id.slice(0, 8), title: job.id });
  const idCell = el("td");
  if (traceURL && job.trace_id) {
    idCell.append(el("a", {
      href: traceURL.replace("{trace_id}", job.trace_id), target: "_blank", rel: "noopener",
      title: "Open this job's trace",
    }, id));
  } else idCell.append(id);

  const strip = el("span", { className: "stamps" });
  const labels = [];
  job.delivery_log.forEach((d, i) => {
    strip.append(stamp(d.outcome, animate && i >= (drawn ?? 0), d.receive_count));
    labels.push(`delivery ${d.receive_count}: ${d.outcome === "applied" ? "counted" : "skipped"}`);
  });
  let note = "";
  if (job.delivery_log.length === 0) note = "waiting for the worker";
  else if (job.simulate_lost_ack && job.delivery_log.length === 1) note = "acknowledgement lost, redelivery due";
  if (note) {
    strip.append(stamp("waiting", false), el("span", { className: "waiting-note", textContent: note }));
    labels.push(note);
  }
  strip.setAttribute("role", "img");
  strip.setAttribute("aria-label", labels.join(", "));

  const receipt = receiptText(job.receipt);
  const tr = el("tr", {},
    idCell,
    el("td", { textContent: job.account }),
    el("td", { className: "num", textContent: formatCents(job.amount_cents) }),
    el("td", {}, strip),
    el("td", { className: `result ${job.status}`, textContent: job.status === "done" ? "Counted once" : "Queued" }),
    el("td", { className: `receipt ${receipt.tone}`, textContent: receipt.text }),
  );
  if (drawn === undefined && animate) tr.className = "fresh";
  return tr;
}
