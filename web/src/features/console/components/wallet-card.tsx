"use client";

import NumberFlow from "@number-flow/react";
import type { Total } from "../types";

const USD = { style: "currency", currency: "USD" } as const;

/** The wallet as its owner sees it: one balance, summed from the ledger. */
export function WalletCard({ wallet, total }: { wallet: string; total: Total | undefined }) {
  const current = total?.account === wallet ? total : undefined;
  return (
    <section
      aria-labelledby="balance-heading"
      className="relative isolate overflow-hidden rounded-2xl bg-wallet p-6 text-wallet-foreground shadow-[0_1px_0_rgb(255_255_255/0.08)_inset,0_12px_32px_-16px_rgb(20_30_90/0.55)]"
    >
      <svg aria-hidden viewBox="0 0 120 120" className="-top-8 -right-8 -z-10 absolute size-40 opacity-25">
        <circle cx="52" cy="56" r="40" fill="currentColor" opacity="0.35" />
        <circle
          cx="70"
          cy="68"
          r="40"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
          strokeDasharray="6 5"
        />
      </svg>
      <p className="font-mono text-[0.8125rem] opacity-75" translate="no">
        {wallet}
      </p>
      <h2 id="balance-heading" className="mt-6 text-sm opacity-75">
        Balance
      </h2>
      <p className="font-display font-semibold text-[2.75rem] leading-none tracking-[-0.03em] tabular-nums">
        {current ? <NumberFlow value={current.total_cents / 100} format={USD} /> : "$0.00"}
      </p>
      <p className="mt-3 text-[0.8125rem] opacity-75">
        {current
          ? `${current.jobs} ${current.jobs === 1 ? "top-up" : "top-ups"} credited, each counted once.`
          : "No top-ups credited yet."}
      </p>
    </section>
  );
}
