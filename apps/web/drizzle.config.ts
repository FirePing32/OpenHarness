import { defineConfig } from "drizzle-kit";

// Migrations use the direct (unpooled) connection: Neon's pooler runs in
// transaction mode, which migrations should not go through.
export default defineConfig({
  dialect: "postgresql",
  schema: "./src/db/schema.ts",
  out: "./drizzle",
  dbCredentials: { url: process.env.DATABASE_URL_UNPOOLED ?? process.env.DATABASE_URL ?? "" },
  strict: true,
  verbose: true,
});
