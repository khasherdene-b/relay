import { connection } from "next/server";
import { Console } from "@/features/console/components/console";
import { DEFAULT_WALLET } from "@/features/console/config";
import { getConfig, getSnapshot, traceURL } from "@/lib/relay-api";

/**
 * Renders the first frame on the server with live data, then hands over to
 * the client console, which polls /api/snapshot. If the Go API is down the
 * page still renders and says so.
 */
export default async function Page() {
  await connection(); // live data: render per request, never at build time
  const [initial, config] = await Promise.all([
    getSnapshot(DEFAULT_WALLET).catch(() => null),
    getConfig().catch(() => ({ fault_injection: false })),
  ]);

  return <Console masthead={<Masthead />} initial={initial} config={config} traceURL={traceURL} />;
}

function Masthead() {
  return (
    <>
      <h1 className="font-serif font-bold text-4xl leading-none tracking-tight">Relay</h1>
      <p className="max-w-[52ch] flex-[1_1_24rem] text-muted-foreground">
        Wallet top-ups arrive through a queue that can deliver twice. Each one moves the balance once.
      </p>
    </>
  );
}
