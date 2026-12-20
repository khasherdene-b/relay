import { ExternalLink } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardAction, CardContent, CardDescription, CardHeader } from "@/components/ui/card";
import { cn } from "@/lib/utils";
import { connector, stops, verdict } from "../lib/journey";
import { formatCents } from "../lib/money";
import type { Job } from "../types";
import styles from "./journey.module.css";
import { LocalTime } from "./local-time";
import { ReceiptDialog } from "./receipt-dialog";

type Props = { job: Job | undefined; traceURL: string };

/** One top-up, step by step: accepted, each delivery, then the receipt. */
export function Journey({ job, traceURL }: Props) {
  if (!job) {
    return (
      <Card className="py-10">
        <CardContent className="text-muted-foreground">
          Top up a wallet to follow it here, step by step.
        </CardContent>
      </Card>
    );
  }

  const list = stops(job);
  const trace = traceURL && job.trace_id ? traceURL.replace("{trace_id}", job.trace_id) : "";

  return (
    <Card className={cn(styles.panel, "gap-6 py-6")} aria-labelledby="journey-title">
      <CardHeader className="px-7">
        <CardDescription>Top-up journey</CardDescription>
        <h2 id="journey-title" className="font-serif font-semibold text-[1.625rem] leading-tight">
          {formatCents(job.amount_cents)} to {job.account}
        </h2>
        <CardDescription className="text-[0.8125rem]">
          Top-up {job.id.slice(0, 8)}, accepted at <LocalTime iso={job.created_at} />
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
                <time className="font-serif text-[0.8125rem] text-muted-foreground">{stop.offset}</time>
              )}
              {stop.receipt === "delivered" && <ReceiptDialog job={job} />}
            </li>
          ))}
        </ol>
      </CardContent>

      {job.status === "done" && (
        <p aria-live="polite" className="mx-7 border-t pt-4 font-medium">
          {verdict(job)}
        </p>
      )}
    </Card>
  );
}
