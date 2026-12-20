// Liveness for the container healthcheck. Does not call the Go API.
export function GET() {
  return Response.json({ ok: true });
}
