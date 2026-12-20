"use server";

import { createJob, RelayError } from "@/lib/relay-api";
import { WALLET_PATTERN } from "./lib/money";
import type { TopUpInput, TopUpResult } from "./types";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

/**
 * Sends a top-up to Relay. The browser makes the idempotency key, so
 * "Retry the same request" can resend it exactly like a client would after a
 * timeout. Input is checked again here: a Server Action is a public endpoint.
 */
export async function topUp(idempotencyKey: string, input: TopUpInput): Promise<TopUpResult> {
  if (!UUID.test(idempotencyKey)) return { ok: false, error: "Invalid request key." };
  if (!WALLET_PATTERN.test(input.account)) {
    return { ok: false, error: "Use lowercase letters, digits, - or _ for the wallet." };
  }
  if (!Number.isSafeInteger(input.amountCents) || input.amountCents <= 0) {
    return { ok: false, error: "Enter an amount above zero, like 12.50." };
  }
  try {
    const { job, replayed } = await createJob(idempotencyKey, {
      account: input.account,
      amount_cents: input.amountCents,
      simulate_lost_ack: input.dropFirstAck,
    });
    return { ok: true, jobId: job.id, replayed };
  } catch (err) {
    if (err instanceof RelayError) return { ok: false, error: err.message };
    throw err;
  }
}
