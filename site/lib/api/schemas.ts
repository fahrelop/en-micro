// zod mirror of docs/lens-api.md. Change both (and internal/api/lens.go) together.
import { z } from "zod";

export const ApiErrorBody = z.object({
  error: z.object({ code: z.string(), message: z.string(), pos: z.number().int().optional() }),
});

export const Plan = z.object({
  plan: z.string(),
  max_page_size: z.number().int(),
  max_results: z.number().int(),
  daily_results: z.number().int(),
  hourly_requests: z.number().int(),
});

export const TLS = z.object({
  valid: z.boolean(),
  problem: z.string().optional(),
  version: z.string(),
  subject: z.string().optional(),
  issuer: z.string().optional(),
  not_after: z.string(),
  sans: z.number().int(),
});

export const Asset = z.object({
  host: z.string(),
  ip: z.string().nullable(),
  status: z.number().int().nullable(),
  final_url: z.string().nullable(),
  server: z.string().nullable(),
  powered_by: z.string().nullable(),
  content_type: z.string().nullable(),
  tls: TLS.nullable(),
  cms: z.string().nullable(),
  cms_verdict: z.string().nullable(),
  techs: z.array(z.string()),
  tech_versions: z.record(z.string()),
  components: z.array(z.string()),
  first_seen: z.string(),
  last_seen: z.string(),
});

export const Usage = z.object({ queries: z.number().int(), results: z.number().int() });

export const SearchResult = z.object({
  query: z.string(),
  page: z.number().int(),
  size: z.number().int(),
  total: z.number().int(),
  total_capped: z.boolean(),
  items: z.array(Asset),
  took_ms: z.number().int(),
  plan: Plan,
  usage: Usage.optional(),
});

export const Facet = z.object({ value: z.string(), count: z.number().int() });

export const Stats = z.object({
  query: z.string(),
  facets: z.object({
    sampled: z.number().int(),
    techs: z.array(Facet),
    servers: z.array(Facet),
    status_codes: z.array(Facet),
  }),
});

export const Overview = z.object({
  overview: z.object({
    assets: z.number().int(),
    with_cms: z.number().int(),
    top_cms: z.array(Facet),
    last_seen: z.string(),
  }),
  updated_at: z.string(),
});

export const Fields = z.object({
  fields: z.array(z.object({ name: z.string(), help: z.string(), exact: z.boolean() })),
  techs: z.array(z.object({ slug: z.string(), name: z.string() })),
  limits: z.object({ anonymous: Plan, free: Plan, count_cap: z.number().int(), query_max_length: z.number().int() }),
});

export const User = z.object({ id: z.string(), email: z.string(), plan: z.string(), created_at: z.string() });

export const Me = z.object({
  user: User.nullable(),
  plan: Plan,
  api_key: z.object({ prefix: z.string(), created_at: z.string(), last_used_at: z.string().nullable() }).nullable().optional(),
  usage: Usage.optional(),
  login_methods: z.array(z.string()).optional(), // "password", "google", "github"
});

export const Providers = z.object({ providers: z.array(z.string()) });

export const UserBody = z.object({ user: User });
export const HostBody = z.object({ asset: Asset });
export const NewKey = z.object({ api_key: z.string(), note: z.string() });

export type Plan = z.infer<typeof Plan>;
export type Asset = z.infer<typeof Asset>;
export type SearchResult = z.infer<typeof SearchResult>;
export type Stats = z.infer<typeof Stats>;
export type Facet = z.infer<typeof Facet>;
export type Overview = z.infer<typeof Overview>;
export type Fields = z.infer<typeof Fields>;
export type Me = z.infer<typeof Me>;
