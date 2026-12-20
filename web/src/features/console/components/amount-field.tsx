import type { Ref } from "react";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { AMOUNT_PRESETS } from "../config";

type Props = {
  id: string;
  value: string;
  error: string;
  onChange: (value: string) => void;
  inputRef: Ref<HTMLInputElement>;
};

/** Amount in dollars, with quick presets. Errors show under the field. */
export function AmountField({ id, value, error, onChange, inputRef }: Props) {
  return (
    <div className="grid gap-2">
      <Label htmlFor={id}>Amount</Label>
      <div className="relative">
        <span className="-translate-y-1/2 pointer-events-none absolute top-1/2 left-3.5 font-display text-muted-foreground text-xl">
          $
        </span>
        <Input
          ref={inputRef}
          id={id}
          name="amount"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          inputMode="decimal"
          autoComplete="off"
          placeholder="12.50…"
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className="h-12 bg-background pl-8 font-display font-medium text-xl tabular-nums md:text-xl"
        />
      </div>
      <ToggleGroup
        type="single"
        value={value}
        onValueChange={(v) => v && onChange(v)}
        aria-label="Quick amounts"
        className="justify-start gap-1.5"
      >
        {AMOUNT_PRESETS.map((p) => (
          <ToggleGroupItem
            key={p}
            value={p}
            size="sm"
            variant="outline"
            className="rounded-full px-3 tabular-nums"
          >
            ${p.replace(/\.00$/, "")}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
      {error && (
        <p id={`${id}-error`} className="font-medium text-destructive text-sm">
          {error}
        </p>
      )}
    </div>
  );
}
