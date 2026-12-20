"use client";

import { RotateCcw } from "lucide-react";
import { type FormEvent, useId, useRef, useState, useTransition } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Tooltip, TooltipContent, TooltipTrigger } from "@/components/ui/tooltip";
import { topUp } from "../actions";
import { DEFAULT_AMOUNT } from "../config";
import { formatCents, toCents } from "../lib/money";
import type { TopUpInput } from "../types";
import { AmountField } from "./amount-field";
import { type Scenario, ScenarioPicker } from "./scenario-picker";
import { WalletPicker } from "./wallet-picker";

type Props = {
  faultInjection: boolean;
  wallet: string;
  onWalletChange: (wallet: string) => void;
  onSent: (jobId: string) => void;
};

export function TopUpForm({ faultInjection, wallet, onWalletChange, onSent }: Props) {
  const id = useId();
  const amountRef = useRef<HTMLInputElement>(null);
  const [amount, setAmount] = useState(DEFAULT_AMOUNT);
  const [scenario, setScenario] = useState<Scenario>("lost-ack");
  const [amountError, setAmountError] = useState("");
  const [serverError, setServerError] = useState("");
  const [last, setLast] = useState<{ key: string; input: TopUpInput } | null>(null);
  const [pending, startTransition] = useTransition();

  const cents = toCents(amount);

  function send(key: string, input: TopUpInput) {
    startTransition(async () => {
      const result = await topUp(key, input);
      if (!result.ok) {
        setServerError(result.error);
        return;
      }
      setServerError("");
      toast.success(result.replayed ? "Same top-up returned" : "Top-up accepted", {
        description: result.replayed
          ? "The idempotency key matched. Nothing new was queued or credited."
          : "Waiting for a worker to credit the wallet.",
      });
      onSent(result.jobId);
    });
  }

  function onSubmit(e: FormEvent) {
    e.preventDefault();
    if (cents === null) {
      setAmountError("Enter an amount above zero, like 12.50.");
      amountRef.current?.focus();
      return;
    }
    setAmountError("");
    const next = {
      key: crypto.randomUUID(),
      input: { account: wallet, amountCents: cents, dropFirstAck: faultInjection && scenario === "lost-ack" },
    };
    setLast(next);
    send(next.key, next.input);
  }

  return (
    <form
      onSubmit={onSubmit}
      noValidate
      aria-labelledby={`${id}-title`}
      className="grid gap-6 rounded-2xl border bg-card p-6 shadow-xs"
    >
      <h2 id={`${id}-title`} className="font-display font-semibold text-xl tracking-tight">
        Top up a wallet
      </h2>

      <WalletPicker value={wallet} onChange={onWalletChange} />
      <AmountField
        id={`${id}-amount`}
        value={amount}
        error={amountError}
        inputRef={amountRef}
        onChange={(v) => {
          setAmount(v);
          if (amountError) setAmountError("");
        }}
      />
      {faultInjection && <ScenarioPicker value={scenario} onChange={setScenario} />}

      <div className="grid gap-2">
        <Button type="submit" size="lg" disabled={pending} className="h-12 text-base touch-manipulation">
          {pending ? "Sending…" : cents === null ? "Top up" : `Top up ${formatCents(cents)}`}
        </Button>
        <Tooltip>
          <TooltipTrigger asChild>
            <Button
              type="button"
              variant="ghost"
              disabled={!last || pending}
              onClick={() => last && send(last.key, last.input)}
              className="h-10 touch-manipulation text-primary"
            >
              <RotateCcw data-icon="inline-start" />
              Retry the same request
            </Button>
          </TooltipTrigger>
          <TooltipContent className="max-w-60 text-balance">
            Sends the last top-up again with the same idempotency key, like an app retrying after a timeout.
            It is never credited twice.
          </TooltipContent>
        </Tooltip>
      </div>

      <p role="status" aria-live="polite" className="font-medium text-destructive text-sm empty:hidden">
        {serverError}
      </p>
    </form>
  );
}
