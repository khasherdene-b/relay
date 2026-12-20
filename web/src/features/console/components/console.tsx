"use client";

import { type ReactNode, useState } from "react";
import { DEFAULT_WALLET } from "../config";
import { useSnapshot } from "../hooks/use-snapshot";
import type { ServerConfig, Snapshot } from "../types";
import { ConnectionStatus } from "./connection-status";
import { Journey } from "./journey";
import { RecentTopUps } from "./recent-top-ups";
import { ThemeToggle } from "./theme-toggle";
import { TopUpForm } from "./top-up-form";
import { Totals } from "./totals";
import { WalletCard } from "./wallet-card";

type Props = {
  /** Server-rendered pieces: logo, tool links, headline. */
  brand: ReactNode;
  tools: ReactNode;
  hero: ReactNode;
  initial: Snapshot | null;
  initialTopUp: string | null;
  config: ServerConfig;
  traceURL: string;
};

/** The console's state lives here: which wallet and which top-up to show. */
export function Console({ brand, tools, hero, initial, initialTopUp, config, traceURL }: Props) {
  const [wallet, setWallet] = useState<string>(DEFAULT_WALLET);
  const [selectedId, setSelectedId] = useState<string | null>(initialTopUp);
  const { snapshot, live, refresh } = useSnapshot(wallet, initial);

  const jobs = snapshot?.jobs ?? [];
  const selected = jobs.find((j) => j.id === selectedId) ?? jobs[0];

  function select(id: string) {
    setSelectedId(id);
    // Keep the open journey in the URL so it can be shared or reloaded.
    window.history.replaceState(null, "", `?topup=${encodeURIComponent(id)}`);
  }

  return (
    <div className="mx-auto max-w-6xl px-5 pb-20 sm:px-8">
      <header className="flex items-center gap-4 border-b py-4">
        {brand}
        <div className="ml-auto flex items-center gap-2">
          {tools}
          <ConnectionStatus live={live} />
          <ThemeToggle />
        </div>
      </header>

      <main id="main" tabIndex={-1} className="outline-none">
        {hero}
        <div className="grid items-start gap-8 lg:grid-cols-[22rem_minmax(0,1fr)] lg:gap-10">
          <aside className="grid gap-4 lg:sticky lg:top-6" aria-label="Wallet">
            <WalletCard wallet={wallet} total={snapshot?.total} />
            <TopUpForm
              faultInjection={config.fault_injection}
              wallet={wallet}
              onWalletChange={setWallet}
              onSent={(jobId) => {
                select(jobId);
                refresh();
              }}
            />
          </aside>

          <div className="grid min-w-0 gap-8 *:min-w-0">
            <Journey job={selected} traceURL={traceURL} />
            <Totals stats={snapshot?.stats} />
            <RecentTopUps jobs={jobs} selectedId={selected?.id} onSelect={select} />
          </div>
        </div>
      </main>
    </div>
  );
}
