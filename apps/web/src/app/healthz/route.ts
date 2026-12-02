// Liveness for the container health check: the web server is up. It does not
// call the API or the database, so their outages don't restart this container.
export function GET() {
  return Response.json({ status: "ok" }, { headers: { "Cache-Control": "no-store" } });
}
