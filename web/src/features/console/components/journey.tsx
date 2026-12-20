import { ExternalLink } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { cn } from "@/lib/utils";
import { connector, stops, verdict } from "../lib/journey";
import { formatCents } from "../lib/money";
import type { Job } from "../types";
import { Elapsed } from "./elapsed";
import styles from "./journey.module.css";
import { LocalTime } from "./local-time";
import { ReceiptDialog } from "./receipt-dialog";

type Props = { job: Job | undefined; traceURL: string };

/** One top-up, step by step: accepted, each delivery, then the receipt. */
export function Journey({ job, traceURL }: Props) {
  if (!job) {
    return (
      <Card className="border-dashed py-12 shadow-none">
        <CardContent className="grid justify-items-center gap-1 text-center">
          <p className="font-display font-semibold text-lg">No top-up to follow yet</p>
          <p className="text-muted-foreground text-sm">Send one and watch each delivery arrive here.</p>
        </CardContent>
      </Card>
    );
  }

  const list = stops(job);
  const trace = traceURL && job.trace_id ? traceURL.replace("{trace_id}", job.trace_id) : "";

  return (
    <Card className={cn(styles.panel, "gap-6 rounded-2xl py-6 shadow-xs")} aria-labelledby="journey-title">
      <CardHeader className="px-7">
        <h2
          id="journey-title"
          className="text-balance font-display font-semibold text-[1.75rem] leading-tight tracking-tight"
        >
          {formatCents(job.amount_cents)} to <span translate="no">{job.account.replace("wallet_", "")}</span>
        </h2>
        <CardDescription className="text-[0.8125rem]">
          <span translate="no" className="font-mono">
            {job.id.slice(0, 8)}
          </span>
          , accepted at <LocalTime iso={job.created_at} />
          {job.status !== "done" && (
            <>
              {", "}
              <Elapsed iso={job.created_at} />
            </>
          )}
        </CardDescription>
        {trace && (
          <CardAction>
            <Button asChild variant="link" className="px-0">
              <a href={trace} target="_blank" rel="noopener noreferrer">
                Open trace <ExternalLink data-icon="inline-end" />
              </a>
            </Button>
          </CardAction>
        )}
      </CardHeader>

      <CardContent className="px-7">
        <ol className={styles.rail} aria-label="Steps of this top-up">
          {list.map((stop, i) => (
            <li
              key={`${stop.kind}-${stop.title}`}
              className={cn(styles.stop, styles[stop.kind])}
              data-next={connector(list[i + 1])}
              data-receipt={stop.receipt}
            >
              <span className={styles.mark} aria-hidden />
              <strong className="font-semibold">{stop.title}</strong>
              <span className={cn(styles.detail, "text-[0.8125rem] text-muted-foreground")}>
                {stop.detail}
              </span>
              {stop.offset && (
                <time className="font-mono text-[0.75rem] text-muted-foreground tabular-nums">
                  {stop.offset}
                </time>
              )}
              {stop.receipt === "delivered" && <ReceiptDialog job={job} />}
            </li>
          ))}
        </ol>
      </CardContent>

      {job.status === "done" && (
        <p aria-live="polite" className="mx-7 border-t pt-4 font-medium text-posted">
          {verdict(job)}
        </p>
      )}
    </Card>
  );
}
