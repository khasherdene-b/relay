import { cn } from "@/lib/utils";
import type { Job } from "../types";

const LABEL = { applied: "credited", duplicate: "copy ignored: already in the ledger" } as const;

/** One mark per delivery. A copy is the credited mark, dashed and offset. */
export function Stamp({
  kind,
  className,
}: {
  kind: "applied" | "duplicate" | "waiting";
  className?: string;
}) {
  return (
    <span
      aria-hidden
      className={cn(
        "inline-block size-3.5 shrink-0 rounded-full animate-in zoom-in-50 fade-in duration-300",
        kind === "applied" && "bg-posted",
        kind === "duplicate" && "-translate-x-1 translate-y-0.5 border-[1.5px] border-carbon border-dashed",
        kind === "waiting" &&
          "animate-spin border-[1.5px] border-muted-foreground border-dashed [animation-duration:4s]",
        className,
      )}
    />
  );
}

export function DeliveryStamps({ job }: { job: Job }) {
  const labels = job.delivery_log.map((d) => `delivery ${d.receive_count}: ${LABEL[d.outcome]}`);
  let note = "";
  if (job.delivery_log.length === 0) note = "waiting for a worker";
  else if (job.simulate_lost_ack && job.delivery_log.length === 1) note = "resend due";
  if (note) labels.push(note);

  return (
    <span role="img" aria-label={labels.join(", ")} className="inline-flex items-center gap-1">
      {job.delivery_log.map((d) => (
        <Stamp key={d.receive_count} kind={d.outcome} />
      ))}
      {note && (
        <>
          <Stamp kind="waiting" />
          <span className="ml-1 text-[0.8125rem] text-muted-foreground">{note}</span>
        </>
      )}
    </span>
  );
}
