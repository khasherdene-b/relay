"use client";

import { useEffect, useState } from "react";
import { useMounted } from "@/hooks/use-mounted";

const rtf = new Intl.RelativeTimeFormat("en", { numeric: "auto" });

function relative(iso: string, now: number) {
  const s = Math.round((Date.parse(iso) - now) / 1000);
  if (Math.abs(s) < 60) return rtf.format(s, "second");
  const m = Math.round(s / 60);
  if (Math.abs(m) < 60) return rtf.format(m, "minute");
  const h = Math.round(m / 60);
  if (Math.abs(h) < 24) return rtf.format(h, "hour");
  return rtf.format(Math.round(h / 24), "day");
}

/** "12 seconds ago", in the browser only; the exact time is in the tooltip. */
export function RelativeTime({ iso }: { iso: string }) {
  const mounted = useMounted();
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const t = setInterval(() => setNow(Date.now()), 5000);
    return () => clearInterval(t);
  }, []);
  return (
    <time dateTime={iso} title={mounted ? new Date(iso).toLocaleString() : undefined}>
      {mounted ? relative(iso, now) : ""}
    </time>
  );
}
