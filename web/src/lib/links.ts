// Links to the tools around Relay, shown in the top bar. Empty hides a link.
import "server-only";

export const links = {
  traces: process.env.RELAY_TRACES_URL ?? "",
  metrics: process.env.RELAY_METRICS_URL ?? "",
  source: "https://github.com/khasherdene-b/relay",
};
