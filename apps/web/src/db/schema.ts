import { jsonb, pgTable, text, timestamp } from "drizzle-orm/pg-core";

// Phase 0 baseline: proves the migration pipeline end to end (Drizzle Kit →
// SQL in ./drizzle → one-shot `migrate` container before the API starts).
// Users, orgs and harnesses arrive with Better Auth in Phase 1.
export const appSettings = pgTable("app_settings", {
  key: text("key").primaryKey(),
  value: jsonb("value").notNull(),
  updatedAt: timestamp("updated_at", { withTimezone: true }).notNull().defaultNow(),
});
