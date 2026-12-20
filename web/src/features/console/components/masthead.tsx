import { ArrowUpRight } from "lucide-react";

/** Two receipts: the original, solid, and its carbon copy, dashed and offset. */
export function Mark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" aria-hidden className={className}>
      <circle cx="13" cy="15" r="9" fill="var(--posted)" />
      <circle
        cx="19"
        cy="18"
        r="9"
        fill="none"
        stroke="var(--carbon)"
        strokeWidth="1.75"
        strokeDasharray="3 2.5"
      />
    </svg>
  );
}

export function Brand() {
  return (
    <a
      href="/"
      className="flex items-center gap-2 rounded-md font-display font-semibold text-lg tracking-tight"
    >
      <Mark className="size-7" />
      Relay
    </a>
  );
}

type LinksProps = { traces: string; metrics: string; source: string };

/** Links to the tools around Relay. A link without a URL is left out. */
export function ToolLinks({ traces, metrics, source }: LinksProps) {
  const items = [
    { href: traces, label: "Traces" },
    { href: metrics, label: "Metrics" },
    { href: source, label: "Source" },
  ].filter((l) => l.href);
  return (
    <nav aria-label="Tools" className="flex items-center gap-1 text-sm max-sm:hidden">
      {items.map((l) => (
        <a
          key={l.label}
          href={l.href}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex items-center gap-0.5 rounded-md px-2.5 py-1.5 text-muted-foreground transition-colors hover:bg-muted hover:text-foreground"
        >
          {l.label}
          <ArrowUpRight aria-hidden className="size-3.5 opacity-60" />
        </a>
      ))}
    </nav>
  );
}

export function Hero() {
  return (
    <div className="grid gap-3 pt-10 pb-9 sm:pt-14 sm:pb-11">
      <h1 className="text-balance font-display font-semibold text-[2.5rem] leading-[1.02] tracking-[-0.03em] sm:text-6xl">
        Delivered twice. Credited once.
      </h1>
      <p className="max-w-[58ch] text-pretty text-muted-foreground sm:text-lg">
        Top up a wallet and follow the money. The queue may hand the same top-up to a worker twice; the ledger
        keeps one entry, and the receipt reaches the wallet app signed.
      </p>
    </div>
  );
}
