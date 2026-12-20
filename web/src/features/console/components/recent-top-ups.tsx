import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table";
import { cn } from "@/lib/utils";
import { formatCents } from "../lib/money";
import type { Job } from "../types";
import { DeliveryStamps, Stamp } from "./delivery-stamps";

type Props = { jobs: Job[]; selectedId: string | undefined; onSelect: (id: string) => void };

function receiptText(job: Job): { text: string; tone: string } {
  const r = job.receipt;
  if (!r) return { text: "–", tone: "" };
  if (r.status === "delivered") {
    return { text: r.attempts > 1 ? `Sent on attempt ${r.attempts}` : "Sent", tone: "text-posted" };
  }
  if (r.status === "failed") return { text: "Failed", tone: "text-destructive" };
  return { text: r.attempts > 0 ? `Retrying (${r.attempts})` : "Queued", tone: "" };
}

export function RecentTopUps({ jobs, selectedId, onSelect }: Props) {
  return (
    <section aria-labelledby="recent-heading">
      <div className="mb-2 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-2">
        <h2 id="recent-heading" className="font-semibold">
          Recent top-ups
        </h2>
        <p aria-hidden className="flex gap-4 text-[0.8125rem] text-muted-foreground">
          <span className="inline-flex items-center gap-1.5">
            <Stamp kind="applied" />
            credited
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Stamp kind="duplicate" className="translate-0" />
            copy ignored
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Stamp kind="waiting" />
            waiting
          </span>
        </p>
      </div>

      {jobs.length === 0 ? (
        <p className="max-w-prose py-8 text-muted-foreground">
          No top-ups yet. Send one with the dropped acknowledgement on, then watch its second delivery get
          ignored.
        </p>
      ) : (
        <Table>
          <TableHeader>
            <TableRow className="border-foreground hover:bg-transparent">
              <TableHead>Top-up</TableHead>
              <TableHead className="max-sm:hidden">Wallet</TableHead>
              <TableHead className="text-right">Amount</TableHead>
              <TableHead>Deliveries</TableHead>
              <TableHead>Result</TableHead>
              <TableHead className="max-md:hidden">Receipt</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {jobs.map((job) => {
              const selected = job.id === selectedId;
              const receipt = receiptText(job);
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
                      className="font-mono text-[0.8125rem] text-muted-foreground underline decoration-dotted underline-offset-4"
                    >
                      {job.id.slice(0, 8)}
                    </button>
                  </TableCell>
                  <TableCell className="max-sm:hidden">{job.account}</TableCell>
                  <TableCell className="text-right font-serif text-base">
                    {formatCents(job.amount_cents)}
                  </TableCell>
                  <TableCell>
                    <DeliveryStamps job={job} />
                  </TableCell>
                  <TableCell
                    className={cn(
                      job.status === "done" ? "font-medium text-posted" : "text-muted-foreground",
                    )}
                  >
                    {job.status === "done" ? "Credited once" : "Queued"}
                  </TableCell>
                  <TableCell className={cn("max-md:hidden text-muted-foreground", receipt.tone)}>
                    {receipt.text}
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
