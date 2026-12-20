import { ToggleGroup, ToggleGroupItem } from "@/components/ui/toggle-group";
import { WALLETS } from "../config";

/** Pick one of the demo wallets. Each keeps its own balance and history. */
export function WalletPicker({ value, onChange }: { value: string; onChange: (wallet: string) => void }) {
  return (
    <fieldset className="grid gap-2">
      <legend className="mb-2 font-medium text-sm">Wallet</legend>
      <ToggleGroup
        type="single"
        value={value}
        onValueChange={(v) => v && onChange(v)}
        className="flex-wrap justify-start gap-1.5"
      >
        {WALLETS.map((w) => (
          <ToggleGroupItem
            key={w}
            value={w}
            size="sm"
            variant="outline"
            translate="no"
            className="rounded-full px-3 capitalize data-[state=on]:border-primary data-[state=on]:bg-primary/10 data-[state=on]:text-primary"
          >
            {w.replace("wallet_", "")}
          </ToggleGroupItem>
        ))}
      </ToggleGroup>
    </fieldset>
  );
}
