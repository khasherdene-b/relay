import { useId } from "react";
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group";
import { cn } from "@/lib/utils";

const SCENARIOS = [
  {
    value: "normal",
    title: "Normal",
    detail: "The queue delivers once and the receipt arrives on the first try.",
  },
  {
    value: "lost-ack",
    title: "Lost acknowledgement",
    detail: "The worker credits the wallet but the queue never hears back, so it delivers the top-up again.",
  },
] as const;

export type Scenario = (typeof SCENARIOS)[number]["value"];

/** What should go wrong on the way. Shown only when the server allows fault injection. */
export function ScenarioPicker({ value, onChange }: { value: Scenario; onChange: (s: Scenario) => void }) {
  const id = useId();
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-2 font-medium text-sm">What happens on the way</legend>
      <RadioGroup value={value} onValueChange={(v) => onChange(v as Scenario)} className="gap-2">
        {SCENARIOS.map((s) => (
          <label
            key={s.value}
            htmlFor={`${id}-${s.value}`}
            className={cn(
              "grid cursor-pointer grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 rounded-xl border bg-background/60 p-3 transition-colors",
              "hover:border-foreground/25 has-data-[state=checked]:border-primary has-data-[state=checked]:bg-primary/5",
              "has-focus-visible:ring-[3px] has-focus-visible:ring-ring/50",
            )}
          >
            <RadioGroupItem id={`${id}-${s.value}`} value={s.value} className="row-span-2 mt-0.5" />
            <span className="font-medium text-sm">{s.title}</span>
            <span className="text-[0.8125rem] text-muted-foreground leading-snug">{s.detail}</span>
          </label>
        ))}
      </RadioGroup>
    </fieldset>
  );
}
