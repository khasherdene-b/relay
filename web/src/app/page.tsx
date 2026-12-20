import { connection } from "next/server";
import { Console } from "@/features/console/components/console";
import { Brand, Hero, ToolLinks } from "@/features/console/components/masthead";
import { DEFAULT_WALLET } from "@/features/console/config";
import { links } from "@/lib/links";
import { getConfig, getSnapshot, traceURL } from "@/lib/relay-api";

type Props = { searchParams: Promise<{ topup?: string | string[] }> };

/**
 * Renders the first frame on the server with live data, then hands over to
 * the client console, which polls /api/snapshot. If the Go API is down the
 * page still renders and says so. `?topup=<id>` opens that top-up's journey.
 */
export default async function Page({ searchParams }: Props) {
  await connection(); // live data: render per request, never at build time
  const [initial, config, params] = await Promise.all([
    getSnapshot(DEFAULT_WALLET).catch(() => null),
    getConfig().catch(() => ({ fault_injection: false })),
    searchParams,
  ]);
  const topup = typeof params.topup === "string" ? params.topup : null;

  return (
    <Console
      brand={<Brand />}
      tools={<ToolLinks {...links} />}
      hero={<Hero />}
      initial={initial}
      initialTopUp={topup}
      config={config}
      traceURL={traceURL}
    />
  );
}
