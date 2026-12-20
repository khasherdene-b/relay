"use client";

import { type ReactNode, useState } from "react";
import { DEFAULT_WALLET } from "../config";
import { useSnapshot } from "../hooks/use-snapshot";
import type { ServerConfig, Snapshot } from "../types";
import { Balance } from "./balance";
import { ConnectionStatus } from "./connection-status";
import { Journey } from "./journey";
import { RecentTopUps } from "./recent-top-ups";
import { ThemeToggle } from "./theme-toggle";
import { TopUpForm } from "./top-up-form";
import { Totals } from "./totals";

type Props = {
  /** Server-rendered title and lede. */
  masthead: ReactNode;
  initial: Snapshot | null;
  config: ServerConfig;
  traceURL: string;
};

/** The console's state lives here: which wallet and which top-up to show. */
export function Console({ masthead, initial, config, traceURL }: Props) {
  const [wallet, setWallet] = useState(DEFAULT_WALLET);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const { snapshot, live, refresh } = useSnapshot(wallet, initial);

  const jobs = snapshot?.jobs ?? [];
  const selected = jobs.find((j) => j.id === selectedId) ?? jobs[0];

  return (
    <div className="mx-auto max-w-6xl px-5 pb-16 sm:px-6">
      <header className="flex flex-wrap items-baseline gap-x-6 gap-y-2 pt-8 pb-7 sm:pt-10">
        {masthead}
        <div className="ml-auto flex items-center gap-3">
          <ConnectionStatus live={live} />
          <ThemeToggle />
        </div>
      </header>

      <div className="grid items-start gap-10 lg:grid-cols-[18.5rem_minmax(0,1fr)] lg:gap-11">
        <aside className="grid gap-9 lg:sticky lg:top-6">
          <TopUpForm
            faultInjection={config.fault_injection}
            wallet={wallet}
            onWalletChange={setWallet}
            onSent={(jobId) => {
              setSelectedId(jobId);
              refresh();
            }}
          />
          <Balance total={snapshot?.total} />
        </aside>

        <main className="grid min-w-0 gap-9 *:min-w-0">
          <Journey job={selected} traceURL={traceURL} />
          <Totals stats={snapshot?.stats} />
          <RecentTopUps jobs={jobs} selectedId={selected?.id} onSelect={setSelectedId} />
        </main>
      </div>
    </div>
  );
}
