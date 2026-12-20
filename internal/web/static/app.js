// Relay console: top up a wallet, then follow the top-up through its
// deliveries and receipt. Polls once a second while the tab is visible.
import { ApiError, api, apiKey } from "./api.js";
import { renderJourney } from "./journey.js";
import { formatCents, row } from "./render.js";

const $ = (id) => document.getElementById(id);
const feedback = $("feedback");
const resend = $("resend");

let config = { fault_injection: false, auth_required: false };
let last = null; // { key, body } of the last request, for "retry"
let selected = null; // id of the top-up shown in the journey
const drawn = new Map(); // job id -> stamps already on screen
let firstPaint = true;

// "12.50" -> 1250, without floating point.
function toCents(text) {
  const m = /^\s*(\d{1,10})(?:\.(\d{1,2}))?\s*$/.exec(text);
  if (!m) return null;
  const cents = Number(m[1]) * 100 + Number((m[2] ?? "0").padEnd(2, "0"));
  return cents > 0 ? cents : null;
}

function say(text, tone = "ok") {
  feedback.textContent = text;
  feedback.dataset.tone = tone;
}

function explain(err) {
  if (err instanceof ApiError && err.status === 401) return "Enter a valid API key above.";
  if (err instanceof ApiError) return err.message;
  return "Could not reach the API. Is it running?";
}

async function send(key, body) {
  try {
    const { status, data } = await api.createJob(key, body);
    say(status === 202
      ? "Top-up accepted. Waiting for a worker."
      : "Same top-up returned. Nothing new was queued or credited.");
    selected = data.id;
    $("account").dataset.watch = body.account;
    refresh();
  } catch (err) {
    say(explain(err), "error");
  }
}

$("send").addEventListener("submit", (e) => {
  e.preventDefault();
  const account = $("account");
  const amount = $("amount");
  const cents = toCents(amount.value);
  account.setAttribute("aria-invalid", String(!account.checkValidity()));
  amount.setAttribute("aria-invalid", String(cents === null));
  if (!account.checkValidity()) return say("Use lowercase letters, digits, - or _ for the wallet.", "error");
  if (cents === null) return say("Enter an amount above zero, like 12.50.", "error");

  last = {
    key: crypto.randomUUID(),
    body: { account: account.value, amount_cents: cents, simulate_lost_ack: config.fault_injection && $("lose").checked },
  };
  resend.disabled = false;
  send(last.key, last.body);
});

resend.addEventListener("click", () => last && send(last.key, last.body));
$("apikey").addEventListener("change", (e) => { apiKey.set(e.target.value.trim()); refresh(); });
$("account").addEventListener("change", (e) => { e.target.dataset.watch = ""; refresh(); });
for (const b of document.querySelectorAll(".presets button")) {
  b.addEventListener("click", () => { $("amount").value = b.dataset.amount; $("amount").focus(); });
}
$("rows").addEventListener("click", (e) => {
  const tr = e.target.closest("tr[data-id]");
  if (!tr) return;
  selected = tr.dataset.id;
  refresh();
});

function setConnection(live) {
  $("conn").textContent = live ? "Live" : "API unreachable";
  $("conn").dataset.state = live ? "live" : "down";
}

async function refresh() {
  const account = $("account").dataset.watch || $("account").value;
  try {
    const [stats, jobs, total] = await Promise.all([api.stats(), api.recent(25), api.total(account)]);
    for (const dd of document.querySelectorAll("#flow dd")) dd.textContent = stats[dd.dataset.k].toLocaleString("en-US");
    $("flow-receipts").hidden = stats.receipts_delivered + stats.receipts_pending + stats.receipts_failed === 0;

    if (!jobs.some((j) => j.id === selected)) selected = jobs[0]?.id ?? null;
    $("rows").replaceChildren(...jobs.map((job) => {
      const tr = row(job, { drawn: drawn.get(job.id), animate: !firstPaint, selected: job.id === selected });
      drawn.set(job.id, job.delivery_log.length);
      return tr;
    }));
    $("empty").hidden = jobs.length > 0;
    renderJourney(jobs.find((j) => j.id === selected), { traceURL: config.trace_url, animate: !firstPaint });

    $("total-amount").textContent = formatCents(total.total_cents);
    $("total-note").textContent =
      `${total.account}: ${total.jobs} ${total.jobs === 1 ? "top-up" : "top-ups"} credited, summed from the ledger.`;
    setConnection(true);
    firstPaint = false;
  } catch (err) {
    setConnection(!(err instanceof TypeError));
    if (err instanceof ApiError && err.status === 401) say(explain(err), "error");
  }
}

let timer = null;
function schedule() {
  clearInterval(timer);
  if (document.visibilityState === "visible") timer = setInterval(refresh, 1000);
}
document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") refresh();
  schedule();
});

config = await api.config().catch(() => config);
$("fault-field").hidden = !config.fault_injection;
$("key-field").hidden = !config.auth_required;
$("apikey").value = apiKey.get();
refresh();
schedule();
