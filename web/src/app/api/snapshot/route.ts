// GET /api/snapshot?wallet=… — stats, recent top-ups and one wallet's balance
// in a single response, so the console polls one URL instead of three.
import { WALLET_PATTERN } from "@/features/console/lib/money";
import { getSnapshot, RelayError } from "@/lib/relay-api";

export async function GET(request: Request) {
  const wallet = new URL(request.url).searchParams.get("wallet") ?? "";
  if (!WALLET_PATTERN.test(wallet)) {
    return Response.json({ error: "Invalid wallet." }, { status: 400 });
  }
  try {
    return Response.json(await getSnapshot(wallet));
  } catch (err) {
    const status = err instanceof RelayError ? err.status : 500;
    const message = err instanceof RelayError ? err.message : "Unexpected error.";
    return Response.json({ error: message }, { status });
  }
}
