import type { Metadata } from "next";
import { Topbar } from "@/components/topbar";
import { env } from "@/env";
import { getApiStatus } from "@/lib/api";

export const metadata: Metadata = { title: "Status", robots: { index: false } };

function Row({ name, ok, detail }: { name: string; ok: boolean; detail: string }) {
  return (
    <tr>
      <th scope="row">{name}</th>
      <td>
        <span className={ok ? "pill ok" : "pill bad"}>{ok ? "Operational" : "Unavailable"}</span>
      </td>
      <td className="mono">{detail}</td>
    </tr>
  );
}

export default async function StatusPage() {
  const api = await getApiStatus();
  const db = api.ok ? api.data.db : undefined;
  return (
    <>
      <Topbar />
      <main className="page">
        <h1 className="page-title">Status</h1>
        <p className="muted">Live checks from this server, rendered on every request.</p>
        <div className="card table-card">
          <table className="status-table">
            <thead>
              <tr>
                <th scope="col">Component</th>
                <th scope="col">State</th>
                <th scope="col">Detail</th>
              </tr>
            </thead>
            <tbody>
              <Row name="Web app" ok detail={`commit ${env().GIT_COMMIT.slice(0, 7)}`} />
              <Row
                name="Control-plane API"
                ok={api.ok}
                detail={api.ok ? `${api.data.version} · up ${api.data.uptimeSeconds}s` : api.error}
              />
              <Row
                name="Database"
                ok={db?.status === "ok"}
                detail={
                  db?.status === "ok"
                    ? `${db.latencyMs} ms · ${db.migrations ?? "?"} migrations`
                    : (db?.status ?? "unknown").replace("_", " ")
                }
              />
            </tbody>
          </table>
        </div>
      </main>
    </>
  );
}
