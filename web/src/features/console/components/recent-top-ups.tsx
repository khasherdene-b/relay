import { Badge } from "@/components/ui/badge";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";
import { formatCents } from "../lib/money";
import type { Job } from "../types";
import { DeliveryStamps, Stamp } from "./delivery-stamps";
import { RelativeTime } from "./relative-time";

type Props = { jobs: Job[]; selectedId: string | undefined; onSelect: (id: string) => void };

function receiptBadge(job: Job): { text: string; className: string } | null {
  const r = job.receipt;
  if (!r) return null;
  if (r.status === "delivered") {
    return {
      text: r.attempts > 1 ? `Sent, try ${r.attempts}` : "Sent",
      className: "bg-posted-wash text-posted",
    };
  }
  if (r.status === "failed") return { text: "Failed", className: "bg-destructive/10 text-destructive" };
  return {
    text: r.attempts > 0 ? `Retrying (${r.attempts})` : "Queued",
    className: "bg-muted text-muted-foreground",
  };
}

function Legend() {
  return (
    <p aria-hidden className="flex gap-4 text-[0.8125rem] text-muted-foreground">
      <span className="inline-flex items-center gap-1.5">
        <Stamp kind="applied" />
        credited
      </span>
      <span className="inline-flex items-center gap-1.5">
        <Stamp kind="duplicate" className="translate-0" />
        copy ignored
      </span>
      <span className="inline-flex items-center gap-1.5 max-sm:hidden">
        <Stamp kind="waiting" />
        waiting
      </span>
    </p>
  );
}

export function RecentTopUps({ jobs, selectedId, onSelect }: Props) {
  return (
    <section aria-labelledby="recent-heading" className="rounded-2xl border bg-card p-2 shadow-xs sm:p-3">
      <div className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-2 px-3 pt-2 pb-3">
        <h2 id="recent-heading" className="font-display font-semibold text-lg tracking-tight">
          Recent top-ups
        </h2>
        <Legend />
      </div>

      {jobs.length === 0 ? (
        <p className="max-w-prose px-3 pb-6 text-muted-foreground">
          No top-ups yet. Send one with a lost acknowledgement, then watch its second delivery get ignored.
        </p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow className="hover:bg-transparent">
              <TableHead>Top-up</TableHead>
              <TableHead className="max-sm:hidden">Wallet</TableHead>
              <TableHead className="text-right">Amount</TableHead>
              <TableHead>Deliveries</TableHead>
              <TableHead className="max-sm:hidden">Result</TableHead>
              <TableHead className="max-md:hidden">Receipt</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {jobs.map((job) => {
              const selected = job.id === selectedId;
              const receipt = receiptBadge(job);
              return (
                <TableRow
                  key={job.id}
                  data-state={selected ? "selected" : undefined}
                  onClick={() => onSelect(job.id)}
                  className="cursor-pointer data-[state=selected]:bg-carbon-wash data-[state=selected]:shadow-[inset_3px_0_var(--carbon)]"
                >
                  <TableCell>
                    <button
                      type="button"
                      aria-pressed={selected}
                      aria-label={`Show the journey of top-up ${job.id.slice(0, 8)}`}
                      className="grid rounded-sm text-left outline-none focus-visible:ring-[3px] focus-visible:ring-ring/50"
                    >
                      <span translate="no" className="font-mono text-[0.8125rem]">
                        {job.id.slice(0, 8)}
                      </span>
                      <span className="text-[0.75rem] text-muted-foreground">
                        <RelativeTime iso={job.created_at} />
                      </span>
                    </button>
                  </TableCell>
                  <TableCell className="max-w-32 truncate text-muted-foreground max-sm:hidden" translate="no">
                    {job.account}
                  </TableCell>
                  <TableCell className="text-right font-display font-medium text-base tabular-nums">
                    {formatCents(job.amount_cents)}
                  </TableCell>
                  <TableCell>
                    <DeliveryStamps job={job} />
                  </TableCell>
                  <TableCell className="max-sm:hidden">
                    <Badge
                      className={cn(
                        job.status === "done"
                          ? "bg-posted-wash text-posted"
                          : "bg-muted text-muted-foreground",
                      )}
                    >
                      {job.status === "done" ? "Credited once" : "Queued"}
                    </Badge>
                  </TableCell>
                  <TableCell className="max-md:hidden">
                    {receipt ? <Badge className={receipt.className}>{receipt.text}</Badge> : "–"}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      )}
    </section>
  );
}
