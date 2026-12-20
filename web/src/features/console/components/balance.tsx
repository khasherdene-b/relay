"use client";

import NumberFlow from "@number-flow/react";
import type { Total } from "../types";

const USD = { style: "currency", currency: "USD" } as const;

export function Balance({ total }: { total: Total | undefined }) {
  return (
    <section aria-labelledby="balance-heading" className="border-t pt-7">
      <h2 id="balance-heading" className="font-semibold">
        Balance
      </h2>
      <p className="mt-1 mb-1.5 font-serif font-semibold text-[2.75rem] leading-tight tracking-tight [font-variant-numeric:lining-nums_tabular-nums]">
        {total ? <NumberFlow value={total.total_cents / 100} format={USD} /> : "–"}
      </p>
      <p className="text-[0.8125rem] text-muted-foreground">
        {total
          ? `${total.account}: ${total.jobs} ${total.jobs === 1 ? "top-up" : "top-ups"} credited, summed from the ledger.`
          : "Summed from the ledger, never from deliveries."}
      </p>
    </section>
  );
}
