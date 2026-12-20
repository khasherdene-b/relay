"use client";

import NumberFlow from "@number-flow/react";
import { cn } from "@/lib/utils";
import type { Stats } from "../types";

const ITEMS: { key: keyof Stats; label: string; tone?: string }[] = [
  { key: "jobs", label: "accepted" },
  { key: "outbox_pending", label: "waiting to queue" },
  { key: "deliveries", label: "deliveries" },
  { key: "applied", label: "credited", tone: "text-posted" },
  { key: "duplicates_skipped", label: "copies ignored", tone: "text-carbon" },
  { key: "receipts_delivered", label: "receipts sent" },
];

/** Running totals since the database was created. */
export function Totals({ stats }: { stats: Stats | undefined }) {
  return (
    <section aria-label="Totals since the database was created">
      <dl className="flex flex-wrap gap-x-9 gap-y-3">
        {ITEMS.map(({ key, label, tone }) => (
          <div key={key} className="flex flex-col-reverse">
            <dt className="text-[0.8125rem] text-muted-foreground">{label}</dt>
            <dd className={cn("font-serif font-semibold text-[1.375rem] leading-tight", tone)}>
              <NumberFlow value={stats?.[key] ?? 0} />
            </dd>
          </div>
        ))}
      </dl>
    </section>
  );
}
