"use client";

import dynamic from "next/dynamic";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import type { Job } from "../types";

// Loaded when the dialog first opens, not with the page.
const ReceiptPrinter = dynamic(() => import("@/components/kokonutui/receipt-printer"), {
  ssr: false,
  loading: () => <div className="mx-auto h-80 w-full max-w-72 animate-pulse rounded-lg bg-muted" />,
});

/** The receipt the wallet app received, printed by Kokonut UI's ReceiptPrinter. */
export function ReceiptDialog({ job }: { job: Job }) {
  const attempts = job.receipt?.attempts ?? 1;
  const date = new Date(job.created_at).toLocaleString("en-GB", {
    day: "numeric",
    month: "short",
    year: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });

  return (
    <Dialog>
      <DialogTrigger asChild>
        <Button variant="link" size="sm" className="h-auto justify-self-start px-0 text-[0.8125rem]">
          View receipt
        </Button>
      </DialogTrigger>
      <DialogContent className="sm:max-w-sm">
        <DialogHeader>
          <DialogTitle>Receipt for top-up {job.id.slice(0, 8)}</DialogTitle>
          <DialogDescription>
            {attempts > 1
              ? `Relay sent this ${attempts} times. The wallet app checked the signature and kept one.`
              : "Relay sent this once, signed, and the wallet app kept it."}
          </DialogDescription>
        </DialogHeader>
        <ReceiptPrinter
          className="mx-auto"
          merchant="Relay Wallet"
          order={job.id.slice(0, 8)}
          date={date}
          items={[{ name: "Wallet top-up", quantity: 1, price: job.amount_cents / 100 }]}
          tax={0}
        />
      </DialogContent>
    </Dialog>
  );
}
