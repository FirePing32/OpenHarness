import "server-only";
import { z } from "zod";

// Server-side configuration, validated once at first use. Nothing here is
// exposed to the browser: there are deliberately no NEXT_PUBLIC_ variables.
const schema = z.object({
  API_INTERNAL_URL: z.url().default("http://api:8080"),
  // Absolute site URL for link previews; when unset it comes from the proxy's headers.
  SITE_URL: z.url().optional(),
  // GA4 Measurement ID; anything else is ignored so the env var cannot inject markup.
  OPENHARNESS_GA_ID: z
    .string()
    .regex(/^G-[A-Z0-9]{4,16}$/)
    .optional()
    .catch(undefined),
  GIT_COMMIT: z.string().default("unknown"),
});

export type Env = z.infer<typeof schema>;

let cached: Env | undefined;

export function env(): Env {
  if (!cached) {
    // Compose passes unset variables through as empty strings (`${VAR:-}`);
    // treat those as unset so defaults and optional fields apply.
    const input = Object.fromEntries(Object.entries(process.env).filter(([, v]) => v !== ""));
    const parsed = schema.safeParse(input);
    if (!parsed.success) {
      throw new Error(`Invalid environment: ${z.prettifyError(parsed.error)}`);
    }
    cached = parsed.data;
  }
  return cached;
}
