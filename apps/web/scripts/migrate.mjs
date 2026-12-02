// Applies pending SQL migrations from ./drizzle, then exits. Runs as the
// one-shot `migrate` service before the API and web containers start.
import { drizzle } from "drizzle-orm/postgres-js";
import { migrate } from "drizzle-orm/postgres-js/migrator";
import postgres from "postgres";

const url = process.env.DATABASE_URL_UNPOOLED || process.env.DATABASE_URL;
if (!url) {
  console.error("migrate: set DATABASE_URL_UNPOOLED (or DATABASE_URL)");
  process.exit(1);
}

const sql = postgres(url, { max: 1, onnotice: () => {} });
try {
  const started = Date.now();
  await migrate(drizzle(sql), { migrationsFolder: new URL("../drizzle", import.meta.url).pathname });
  console.log(`migrate: up to date in ${Date.now() - started} ms`);
} catch (err) {
  // The message names the failing statement; connection strings are never logged.
  console.error("migrate: failed:", err instanceof Error ? err.message : err);
  process.exitCode = 1;
} finally {
  await sql.end({ timeout: 5 });
}
