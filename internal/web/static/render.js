// Builds one row of the recent top-ups table with DOM APIs (no innerHTML:
// data stays data).
const money = new Intl.NumberFormat("en-US", { style: "currency", currency: "USD" });
export const formatCents = (cents) => money.format(cents / 100);

export function el(tag, props = {}, ...children) {
  const node = Object.assign(document.createElement(tag), props);
  node.append(...children);
  return node;
}

const STAMP_TITLES = { applied: "credited", duplicate: "copy ignored: already in the ledger", waiting: "waiting" };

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

function deliveries(job, drawn, animate) {
  const strip = el("span", { className: "stamps" });
  const labels = [];
  job.delivery_log.forEach((d, i) => {
    strip.append(stamp(d.outcome, animate && i >= (drawn ?? 0), d.receive_count));
    labels.push(`delivery ${d.receive_count}: ${STAMP_TITLES[d.outcome]}`);
  });
  let note = "";
  if (job.delivery_log.length === 0) note = "waiting for a worker";
  else if (job.simulate_lost_ack && job.delivery_log.length === 1) note = "resend due";
  if (note) {
    strip.append(stamp("waiting", false), el("span", { className: "waiting-note", textContent: note }));
    labels.push(note);
  }
  strip.setAttribute("role", "img");
  strip.setAttribute("aria-label", labels.join(", "));
  return strip;
}

// row renders a job. `drawn` is how many stamps were already on screen, so
// only new deliveries animate; undefined means the row itself is new.
export function row(job, { drawn, animate, selected }) {
  const pick = el("button", { type: "button", className: "pick", title: `Show the journey of ${job.id}` },
    el("code", { textContent: job.id.slice(0, 8) }));
  pick.setAttribute("aria-pressed", String(selected));

  const receipt = receiptText(job.receipt);
  const tr = el("tr", {},
    el("td", {}, pick),
    el("td", { textContent: job.account }),
    el("td", { className: "num", textContent: formatCents(job.amount_cents) }),
    el("td", {}, deliveries(job, drawn, animate)),
    el("td", { className: `result ${job.status}`, textContent: job.status === "done" ? "Credited once" : "Queued" }),
    el("td", { className: `receipt ${receipt.tone}`, textContent: receipt.text }),
  );
  tr.dataset.id = job.id;
  if (selected) tr.dataset.selected = "";
  if (drawn === undefined && animate) tr.className = "fresh";
  return tr;
}
