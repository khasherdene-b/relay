// Money is whole cents end to end, as in the Go API. Never a float.

const usd = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
});

export const formatCents = (cents: number) => usd.format(cents / 100);

/** "12.50" -> 1250. Null for anything that is not a positive amount. */
export function toCents(text: string): number | null {
  const m = /^\s*(\d{1,10})(?:\.(\d{1,2}))?\s*$/.exec(text);
  if (!m) return null;
  const cents = Number(m[1]) * 100 + Number((m[2] ?? "0").padEnd(2, "0"));
  return cents > 0 ? cents : null;
}

/** Wallet IDs follow the API's account rule. */
export const WALLET_PATTERN = /^[a-z0-9_-]{1,64}$/;
