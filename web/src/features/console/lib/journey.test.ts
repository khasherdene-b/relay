import { describe, expect, it } from "vitest";
import type { Job } from "../types";
import { connector, stops, verdict } from "./journey";

const base: Job = {
  id: "6fa3cd84-0000-4000-8000-000000000000",
  account: "wallet_aurora",
  amount_cents: 4000,
  simulate_lost_ack: true,
  status: "queued",
  deliveries: 0,
  created_at: "2026-12-20T15:00:00.000Z",
  processed_at: null,
  delivery_log: [],
  receipt: null,
};

const credited = { receive_count: 1, outcome: "applied", received_at: "2026-12-20T15:00:00.300Z" } as const;
const copy = { receive_count: 2, outcome: "duplicate", received_at: "2026-12-20T15:00:05.300Z" } as const;

describe("stops", () => {
  it("waits for a worker before the first delivery", () => {
    expect(stops(base).map((s) => s.kind)).toEqual(["accepted", "waiting"]);
  });

  it("expects a resend after the first acknowledgement is dropped", () => {
    const job = { ...base, status: "done" as const, delivery_log: [credited] };
    const last = stops(job).at(-1);
    expect(last?.kind).toBe("waiting");
    expect(last?.title).toBe("Delivery 2");
  });

  it("shows the copy as ignored, with time offsets", () => {
    const job: Job = {
      ...base,
      status: "done",
      delivery_log: [credited, copy],
      receipt: { status: "delivered", attempts: 2 },
    };
    const list = stops(job);
    expect(list.map((s) => s.kind)).toEqual(["accepted", "applied", "duplicate", "receipt"]);
    expect(list.map((s) => s.offset)).toEqual(["+0.0 s", "+0.3 s", "+5.3 s", undefined]);
    expect(list[3].detail).toBe("Sent on attempt 2");
  });
});

describe("connector", () => {
  it("dashes the line to a receipt that is not sent yet", () => {
    expect(connector({ kind: "receipt", title: "", detail: "", receipt: "pending" })).toBe("waiting");
    expect(connector({ kind: "receipt", title: "", detail: "", receipt: "delivered" })).toBe("receipt");
    expect(connector(undefined)).toBeUndefined();
  });
});

describe("verdict", () => {
  it("is empty until the top-up is credited", () => {
    expect(verdict(base)).toBe("");
  });

  it("says delivered twice, credited once", () => {
    const job: Job = {
      ...base,
      status: "done",
      delivery_log: [credited, copy],
      receipt: { status: "delivered", attempts: 2 },
    };
    expect(verdict(job)).toBe(
      "Delivered 2 times, credited once. The balance moved by $40.00 one time. " +
        "The receipt went out 2 times; the wallet app kept one.",
    );
  });
});
