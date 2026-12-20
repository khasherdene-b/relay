"use client";

import { type FormEvent, useId, useState, useTransition } from "react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { topUp } from "../actions";
import { AMOUNT_PRESETS, DEFAULT_AMOUNT } from "../config";
import { toCents, WALLET_PATTERN } from "../lib/money";
import type { TopUpInput } from "../types";

type Props = {
  faultInjection: boolean;
  wallet: string;
  onWalletChange: (wallet: string) => void;
  onSent: (jobId: string) => void;
};

const hint = "text-[0.8125rem] text-muted-foreground";

export function TopUpForm({ faultInjection, wallet, onWalletChange, onSent }: Props) {
  const id = useId();
  const [draftWallet, setDraftWallet] = useState(wallet);
  const [amount, setAmount] = useState(DEFAULT_AMOUNT);
  const [dropAck, setDropAck] = useState(true);
  const [error, setError] = useState("");
  const [last, setLast] = useState<{ key: string; input: TopUpInput } | null>(null);
  const [pending, startTransition] = useTransition();

  const walletValid = WALLET_PATTERN.test(draftWallet);
  const cents = toCents(amount);

  function send(key: string, input: TopUpInput) {
    startTransition(async () => {
      const result = await topUp(key, input);
      if (!result.ok) {
        setError(result.error);
        return;
      }
      setError("");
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
    if (!walletValid) return setError("Use lowercase letters, digits, - or _ for the wallet.");
    if (cents === null) return setError("Enter an amount above zero, like 12.50.");
    onWalletChange(draftWallet);
    const next = {
      key: crypto.randomUUID(),
      input: { account: draftWallet, amountCents: cents, dropFirstAck: faultInjection && dropAck },
    };
    setLast(next);
    send(next.key, next.input);
  }

  return (
    <form onSubmit={onSubmit} noValidate className="grid gap-5">
      <h2 className="font-semibold">Top up a wallet</h2>

      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-wallet`}>Wallet</Label>
        <Input
          id={`${id}-wallet`}
          value={draftWallet}
          onChange={(e) => setDraftWallet(e.target.value)}
          onBlur={() => walletValid && onWalletChange(draftWallet)}
          aria-invalid={!walletValid}
          aria-describedby={`${id}-wallet-hint`}
          autoComplete="off"
          spellCheck={false}
          className="h-10 bg-card"
        />
        <p id={`${id}-wallet-hint`} className={hint}>
          Lowercase letters, digits, - and _.
        </p>
      </div>

      <div className="grid gap-1.5">
        <Label htmlFor={`${id}-amount`}>Amount</Label>
        <div className="relative">
          <span className="-translate-y-1/2 pointer-events-none absolute top-1/2 left-3 text-muted-foreground">
            $
          </span>
          <Input
            id={`${id}-amount`}
            value={amount}
            onChange={(e) => setAmount(e.target.value)}
            inputMode="decimal"
            aria-invalid={amount !== "" && cents === null}
            aria-describedby={`${id}-amount-hint`}
            className="h-10 bg-card pl-6 font-serif text-lg md:text-lg"
          />
        </div>
        <ToggleGroup
          type="single"
          value={amount}
          onValueChange={(v) => v && setAmount(v)}
          aria-label="Quick amounts"
          className="justify-start gap-1.5"
        >
          {AMOUNT_PRESETS.map((p) => (
            <ToggleGroupItem key={p} value={p} size="sm" variant="outline" className="rounded-full px-3">
              ${p.replace(/\.00$/, "")}
            </ToggleGroupItem>
          ))}
        </ToggleGroup>
        <p id={`${id}-amount-hint`} className={hint}>
          Stored as whole cents, never as a float.
        </p>
      </div>

      {faultInjection && (
        <div className="grid grid-cols-[auto_1fr] gap-3">
          <Checkbox
            id={`${id}-drop`}
            checked={dropAck}
            onCheckedChange={(v) => setDropAck(v === true)}
            className="mt-0.5"
          />
          <Label htmlFor={`${id}-drop`} className="grid gap-1 font-medium leading-snug">
            Drop the worker's first acknowledgement
            <span className={`${hint} font-normal`}>
              The worker credits the wallet, but the queue never hears back and delivers the top-up again
              about 5&nbsp;seconds later. The receipt's first response is dropped too.
            </span>
          </Label>
        </div>
      )}

      <div className="grid gap-2">
        <Button type="submit" size="lg" disabled={pending} className="h-10 text-[0.9375rem]">
          {pending ? "Sending…" : "Top up"}
        </Button>
        <Button
          type="button"
          variant="outline"
          size="lg"
          disabled={!last || pending}
          onClick={() => last && send(last.key, last.input)}
          className="h-10 text-[0.9375rem] text-primary"
        >
          Retry the same request
        </Button>
        <p className={hint}>
          A retry reuses the idempotency key, like a phone app resending after a timeout.
        </p>
      </div>

      <p role="status" aria-live="polite" className="text-destructive text-sm font-medium empty:hidden">
        {error}
      </p>
    </form>
  );
}
