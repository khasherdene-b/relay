"use client";

import { useMounted } from "@/hooks/use-mounted";

/** A time in the reader's own time zone; blank until the browser renders it. */
export function LocalTime({ iso }: { iso: string }) {
  const mounted = useMounted();
  return (
    <time dateTime={iso} className="inline-block min-w-[6ch]">
      {mounted ? new Date(iso).toLocaleTimeString("en-US") : ""}
    </time>
  );
}
