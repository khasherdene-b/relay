"use client";

import NumberFlow from "@number-flow/react";
import { cn } from "@/lib/utils";
import type { Stats } from "../types";

const ITEMS: { key: keyof Stats; label: string; tone?: string }[] = [
  { key: "jobs", label: "accepted" },
  { key: "outbox_pending", label: "in the outbox" },
  { key: "deliveries", label: "deliveries" },
  { key: "applied", label: "credited", tone: "text-posted" },
  { key: "duplicates_skipped", label: "copies ignored", tone: "text-carbon" },
  { key: "receipts_delivered", label: "receipts sent" },
];

/** Running totals since the database was created. */
export function Totals({ stats }: { stats: Stats | undefined }) {
  return (
    <section aria-label="Totals since the database was created">
      <dl className="grid grid-cols-2 gap-x-6 gap-y-4 rounded-2xl border bg-card px-6 py-5 shadow-xs sm:grid-cols-3 xl:grid-cols-6">
        {ITEMS.map(({ key, label, tone }) => (
          <div key={key} className="flex flex-col-reverse justify-end">
            <dt className="text-[0.8125rem] text-muted-foreground">{label}</dt>
            <dd
              className={cn(
                "font-display font-semibold text-2xl leading-tight tracking-tight tabular-nums",
                tone,
              )}
            >
              <NumberFlow value={stats?.[key] ?? 0} />
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
