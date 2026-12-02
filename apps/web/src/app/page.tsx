import { Topbar } from "@/components/topbar";

const components = [
  "Identity & API",
  "Model adapter",
  "System prompt",
  "Tools",
  "Skills",
  "Memory",
  "Sessions",
  "Context management",
  "Agent loop",
  "Sub-agents",
  "Permissions & sandbox",
  "Guardrails",
  "Hooks",
  "Observability",
];

export default function Home() {
  return (
    <>
      <Topbar />
      <main className="start">
        <section className="hero">
          <div>
            <p className="eyebrow">Agent harness builder</p>
            <h1 className="hero-title">
              Every component of the harness is <em>yours</em>.
            </h1>
            <p className="hero-sub">
              Pick the model, write the prompt, wire up tools, skills, memory, the loop, sub-agents, permissions,
              guardrails and hooks. Test it here, then download a single binary that serves an OpenAI-compatible API.
            </p>
            <div className="hero-flow" aria-hidden="true">
              <span>spec.json</span>→<span>go build</span>→<span>./agent</span>→<span>POST /v1/chat/completions</span>
            </div>
            {/* A plain link, not next/link: /build is served by the builder behind a rewrite. */}
            <a className="cta" href="/build">
              <span>Start building</span>
              <span className="cta-arrow" aria-hidden="true">
                ↗
              </span>
            </a>
          </div>
          <ol className="anatomy card" aria-label="Harness components">
            {components.map((c, i) => (
              <li key={c}>
                <span className="num">{String(i + 1).padStart(2, "0")}</span>
                {c}
              </li>
            ))}
          </ol>
        </section>
        <div className="hero-mark" aria-hidden="true">
          OpenHarness
        </div>
      </main>
    </>
  );
}
