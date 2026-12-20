"use client";

import useSWR from "swr";
import { DEFAULT_WALLET, POLL_MS } from "../config";
import type { Snapshot } from "../types";

async function fetchSnapshot(url: string): Promise<Snapshot> {
  const res = await fetch(url, { cache: "no-store" });
  if (!res.ok) throw new Error(`snapshot: ${res.status}`);
  return res.json();
}

/**
 * Polls /api/snapshot once a second with SWR: one request per key, paused
 * while the tab is hidden, refreshed on focus. `live` turns false when the
 * console's server cannot reach the Relay API.
 */
export function useSnapshot(wallet: string, initial: Snapshot | null) {
  const { data, error, mutate } = useSWR(
    `/api/snapshot?wallet=${encodeURIComponent(wallet)}`,
    fetchSnapshot,
    {
      refreshInterval: POLL_MS,
      refreshWhenHidden: false,
      keepPreviousData: true,
      fallbackData: wallet === DEFAULT_WALLET ? (initial ?? undefined) : undefined,
    },
  );
  return { snapshot: data ?? null, live: !error && data !== undefined, refresh: () => mutate() };
}
