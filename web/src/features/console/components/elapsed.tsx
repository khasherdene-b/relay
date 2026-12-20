"use client";

import { useEffect, useState } from "react";
import { useMounted } from "@/hooks/use-mounted";

/** Seconds since `iso`, ticking while a top-up is still on its way. */
export function Elapsed({ iso }: { iso: string }) {
  const mounted = useMounted();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, []);
  if (!mounted) return null;
  const s = Math.max(0, Math.round((now - Date.parse(iso)) / 1000));
  return (
    <span className="tabular-nums">{s < 60 ? `${s}s` : `${Math.floor(s / 60)}m ${s % 60}s`} in flight</span>
  );
}
