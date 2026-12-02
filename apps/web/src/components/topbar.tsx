import Link from "next/link";

export function Topbar() {
  return (
    <header className="topbar">
      <Link href="/" className="brand" aria-label="OpenHarness home">
        <svg className="brand-mark" viewBox="0 0 32 32" aria-hidden="true">
          <rect width="32" height="32" />
          <path d="M9 9h4v14H9zM19 9h4v14h-4zM13 14h6v4h-6z" />
        </svg>
        <span>OpenHarness</span>
      </Link>
      <nav className="topbar-nav" aria-label="Main">
        <a href="/build">Builder</a>
        <Link href="/status">Status</Link>
        <a href="https://github.com/FirePing32/OpenHarness" rel="noreferrer">
          GitHub
        </a>
      </nav>
    </header>
  );
}
