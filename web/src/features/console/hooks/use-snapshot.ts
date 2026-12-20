"use client";

import { useCallback, useEffect, useState } from "react";
import { POLL_MS } from "../config";
import type { Snapshot } from "../types";

/**
 * Polls /api/snapshot once a second while the tab is visible. `live` turns
 * false when the console's server cannot reach the Relay API.
 */
export function useSnapshot(wallet: string, initial: Snapshot | null) {
  const [snapshot, setSnapshot] = useState(initial);
  const [live, setLive] = useState(initial !== null);

  const refresh = useCallback(
    async (signal?: AbortSignal) => {
      try {
        const res = await fetch(`/api/snapshot?wallet=${encodeURIComponent(wallet)}`, {
          cache: "no-store",
          signal,
        });
        if (!res.ok) throw new Error(String(res.status));
        setSnapshot((await res.json()) as Snapshot);
        setLive(true);
      } catch (err) {
        if (signal?.aborted) return;
        setLive(false);
        if (!(err instanceof Error)) throw err;
      }
    },
    [wallet],
  );

  useEffect(() => {
    const controller = new AbortController();
    let timer: ReturnType<typeof setInterval> | undefined;
    const schedule = () => {
      clearInterval(timer);
      if (document.visibilityState !== "visible") return;
      refresh(controller.signal);
      timer = setInterval(() => refresh(controller.signal), POLL_MS);
    };
    schedule();
    document.addEventListener("visibilitychange", schedule);
    return () => {
      controller.abort();
      clearInterval(timer);
      document.removeEventListener("visibilitychange", schedule);
    };
  }, [refresh]);

  return { snapshot, live, refresh };
}
