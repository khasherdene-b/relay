import { cn } from "@/lib/utils";

export function ConnectionStatus({ live }: { live: boolean }) {
  return (
    <p
      role="status"
      className={cn("flex items-center gap-2 text-sm", live ? "text-muted-foreground" : "text-destructive")}
    >
      <span aria-hidden className={cn("size-2 rounded-full", live ? "bg-posted" : "bg-destructive")} />
      {live ? "Live" : "API unreachable"}
    </p>
  );
}
