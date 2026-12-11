// Runtime schemas for the Admin API v1 contract (docs/api.md).
// Field names follow the contract exactly (snake_case). The mock API validates
// its own responses against these, so contract drift fails the tests.
import { z } from "zod";

const ts = z.string(); // RFC 3339 UTC
const tsOrNull = z.string().nullable();
// The Go controller serialises nil slices/maps as null and some IDs as numbers;
// these helpers normalise that so pages never see null where a list is expected.
const list = <T extends z.ZodTypeAny>(item: T) => z.array(item).nullish().transform((v) => v ?? []);
const numMap = z.record(z.string(), z.number()).nullish().transform((v) => v ?? {});
const id = z.union([z.string(), z.number()]).transform(String);

export const OUTCOMES = [
  "http_response",
  "nxdomain",
  "dns_temporary",
  "timeout",
  "transport",
  "tls",
  "blocked",
  "redirect_limit",
  "rate_limited",
  "invalid",
] as const; // internal/fetch/fetch.go
export const VERDICTS = ["verified", "probable", "no_evidence", "unknown"] as const; // internal/analyze/analyze.go

export const OutcomeCounts = numMap;

export const ApiErrorBody = z.object({
  error: z.object({ code: z.string(), message: z.string() }),
});

export const page = <T extends z.ZodTypeAny>(item: T) =>
  z.object({ items: list(item), next_cursor: z.string().nullish().transform((v) => v || null) });

// Health & auth
export const Health = z.object({
  status: z.string(),
  version: z.string(),
  db: z.string(),
  s3: z.string(),
});
export const User = z.object({ username: z.string() });
export const Me = z.object({ user: User });

// Dashboard
export const Stats = z.object({
  hosts_per_second: z.number(),
  scanned_total: z.number(),
  http_responses_total: z.number(),
  wordpress: z.object({ verified: z.number(), probable: z.number() }),
  campaigns: z.object({ running: z.number(), paused: z.number() }),
  agents: z.object({ online: z.number(), total: z.number() }),
  queue: z.object({ pending: z.number(), leased: z.number() }),
  fleet: z.object({ droplets: z.number(), hourly_cost_usd: z.number(), month_to_date_usd: z.number().nullable() }),
  outcomes_last_hour: OutcomeCounts,
});

// Datasets
export const DatasetSource = z.enum(["upload", "s3", "commoncrawl", "ct", "feed"]);
export const DatasetStatus = z.enum(["importing", "ready", "failed"]);
export const Dataset = z.object({
  id: z.string(),
  name: z.string(),
  source: DatasetSource,
  status: DatasetStatus,
  domains: z.number(),
  duplicates_removed: z.number(),
  invalid_rows: z.number(),
  bytes: z.number(),
  sha256: z.string().nullable(),
  s3_key: z.string().nullable(),
  provenance: z.record(z.string(), z.unknown()).nullish().transform((v) => v ?? {}),
  error: z.string().nullable(),
  created_at: ts,
  ready_at: tsOrNull,
});
export const DatasetPreview = z.object({
  format: z.string(),
  columns: list(z.string()),
  rows: list(z.array(z.string())),
  suggested_column: z.string().nullable(),
});
export const S3Object = z.object({
  key: z.string(),
  name: z.string(),
  bytes: z.number(),
  format: z.string(),
  compressed: z.boolean(),
  last_modified: ts,
  imported_dataset_id: z.string().nullable(),
});
export const DatasetSample = z.object({ domains: list(z.string()) });

// Campaigns
export const CampaignStatus = z.enum([
  "queued",
  "running",
  "paused",
  "stopping",
  "stopped",
  "completed",
  "failed",
]);
export const CampaignOptions = z.object({ components: z.boolean(), only_new: z.boolean() });
export const Campaign = z.object({
  id: z.string(),
  name: z.string(),
  status: CampaignStatus,
  dataset_ids: list(z.string()),
  options: CampaignOptions,
  total: z.number(),
  done: z.number(),
  pending: z.number(),
  leased: z.number(),
  outcomes: OutcomeCounts,
  wordpress: z.object({ verified: z.number(), probable: z.number() }),
  hosts_per_second: z.number(),
  eta_seconds: z.number().nullable(),
  created_at: ts,
  started_at: tsOrNull,
  finished_at: tsOrNull,
});
export const TimeSeries = z.object({
  points: list(z.object({ t: ts, hosts_per_second: z.number(), wordpress_per_minute: z.number() })),
});

// Results & WordPress
export const Verdict = z.enum(VERDICTS);
export const WordPressFinding = z.object({
  verdict: Verdict,
  version: z.string().optional().nullable(),
  evidence: list(z.string()),
  components: list(z.string()),
});
// docs/api.md shows timing as {total_ms}; fetch.Result also has dns/connect/tls/ttfb.
export const Timing = z.object({
  dns_ms: z.number().optional(),
  connect_ms: z.number().optional(),
  tls_ms: z.number().optional(),
  ttfb_ms: z.number().optional(),
  total_ms: z.number().optional(),
});
// Certificate facts recorded while scanning (TLS is not verified, so broken sites are still fingerprinted).
export const TLSInfo = z.object({
  valid: z.boolean(),
  problem: z.string().optional(),
  version: z.string().optional(),
  subject: z.string().optional(),
  issuer: z.string().optional(),
  not_after: z.string().optional(),
  sans: list(z.string()),
});
export const ScanResult = z.object({
  host: z.string(),
  campaign_id: z.string(),
  outcome: z.string(),
  status: z.number().nullable().optional(),
  final_url: z.string().nullable().optional(),
  ip: z.string().nullable().optional(),
  headers: z.record(z.string(), z.string()).nullable().optional(),
  wordpress: WordPressFinding.nullable().optional(),
  timing: Timing.nullish().transform((v) => v ?? {}),
  tls: TLSInfo.nullable().optional(),
  fetched_at: ts,
});
export const WordPressRow = z.object({
  host: z.string(),
  verdict: Verdict,
  version: z.string().nullable(),
  components: list(z.string()),
  ip: z.string().nullable(),
  server: z.string().nullable(),
  first_seen: ts,
  last_seen: ts,
  campaign_id: z.string().nullable(),
});
export const WordPressSummary = z.object({
  total: z.number(),
  by_version: list(z.object({ version: z.string(), count: z.number() })),
  top_components: list(z.object({ name: z.string(), count: z.number() })),
});

// Exports
export const ExportStatus = z.enum(["running", "verified", "failed"]);
export const Export = z.object({
  id: z.string(),
  kind: z.string(),
  status: ExportStatus,
  domains: z.number().nullable(),
  bytes: z.number().nullable(),
  sha256: z.string().nullable(),
  s3_key: z.string().nullable(),
  error: z.string().nullable(),
  created_at: ts,
  finished_at: tsOrNull,
});

// Agents
// Agents report these as free-form maps; missing keys read as 0.
export const NetMbps = z
  .record(z.string(), z.number())
  .nullish()
  .transform((v) => ({ rx: v?.rx ?? 0, tx: v?.tx ?? 0 }));
export const Agent = z.object({
  id: z.string(),
  name: z.string(),
  droplet_id: z.number().nullable(),
  ip: z.string().nullable(),
  version: z.string().nullable(),
  online: z.boolean(),
  last_heartbeat: tsOrNull,
  hosts_per_second: z.number(),
  concurrency: z
    .record(z.string(), z.number())
    .nullish()
    .transform((v) => ({ dns: v?.dns ?? 0, http: v?.http ?? 0 })),
  cpu_percent: z.number(),
  mem_percent: z.number(),
  net_mbps: NetMbps,
  leased: z.number(),
  created_at: ts.optional(),
});
export const CreatedAgent = z.object({ agent: Agent, token: z.string() });

// Fleet
export const DropletStatus = z.enum(["new", "active", "off", "archive"]);
export const Droplet = z.object({
  id: z.number(),
  name: z.string(),
  region: z.string(),
  size: z.string(),
  status: DropletStatus,
  ip: z.string().nullable(),
  created_at: ts,
  price_hourly_usd: z.number(),
  transfer_tb: z.number(),
  agent: z
    .object({
      id: z.string(),
      online: z.boolean(),
      hosts_per_second: z.number(),
      cpu_percent: z.number(),
      net_mbps: NetMbps,
    })
    .nullable(),
  /** Older than 10 min and its agent is not online (cloud-init failed or the agent died). */
  agent_stuck: z.boolean().optional().default(false),
});
export const FleetSettings = z.object({
  autoscale: z.boolean(),
  min: z.number(),
  max: z.number(),
  default_region: z.string(),
  default_size: z.string(),
  budget_monthly_usd: z.number(),
  hostname_domain: z.string(),
  image: z.string().optional(),
  ssh_keys: list(z.string()).optional(),
});
export const Fleet = z.object({
  configured: z.boolean(),
  error: z.string().optional(),
  account: z
    .object({ status: z.string(), droplet_limit: z.number(), email_verified: z.boolean() })
    .nullable(),
  droplets: list(Droplet),
  cost: z.object({
    hourly_usd: z.number(),
    month_to_date_usd: z.number().nullable(),
    projected_month_usd: z.number(),
    budget_monthly_usd: z.number(),
  }),
  bandwidth: z.object({ pool_tb: z.number(), used_tb: z.number(), projected_tb: z.number(), note: z.string().optional() }),
  /** Fields are present only while autoscale is failing (it retries with backoff). */
  autoscale: z
    .object({ last_error: z.string().optional(), last_error_at: z.string().optional(), next_attempt_at: z.string().optional() })
    .optional()
    .default({}),
  settings: FleetSettings,
});
export const FleetOptions = z.object({
  regions: list(z.object({ slug: z.string(), name: z.string(), available: z.boolean() })),
  sizes: list(
    z.object({
      slug: z.string(),
      vcpus: z.number(),
      memory_mb: z.number(),
      price_hourly_usd: z.number(),
      price_monthly_usd: z.number(),
      transfer_tb: z.number(),
      regions: list(z.string()),
    }),
  ),
});
export const CreatedDroplets = z.object({ droplets: list(Droplet) });
export const ScaleResult = z.object({ creating: z.number(), deleting: z.number() });

// Settings, opt-out, audit
export const ScannerSettings = z.object({
  user_agent: z.string(),
  info_url: z.string(),
  abuse_email: z.string(),
  per_ip_limit: z.number(),
  timeout_ms: z.number(),
  max_body_kb: z.number(),
});
export const OptOut = z.object({
  id, // numeric in the controller; normalised to a string
  pattern: z.string(),
  reason: z.string().nullable(),
  created_at: ts,
});
export const AuditEntry = z.object({
  id,
  actor: z.string(),
  action: z.string(),
  target: z.string().nullable(),
  details: z.unknown(),
  created_at: ts,
});

export type Health = z.infer<typeof Health>;
export type TLSInfo = z.infer<typeof TLSInfo>;
export type Me = z.infer<typeof Me>;
export type Stats = z.infer<typeof Stats>;
export type Dataset = z.infer<typeof Dataset>;
export type DatasetStatus = z.infer<typeof DatasetStatus>;
export type DatasetPreview = z.infer<typeof DatasetPreview>;
export type S3Object = z.infer<typeof S3Object>;
export type Campaign = z.infer<typeof Campaign>;
export type CampaignStatus = z.infer<typeof CampaignStatus>;
export type CampaignOptions = z.infer<typeof CampaignOptions>;
export type TimeSeries = z.infer<typeof TimeSeries>;
export type ScanResult = z.infer<typeof ScanResult>;
export type WordPressRow = z.infer<typeof WordPressRow>;
export type WordPressSummary = z.infer<typeof WordPressSummary>;
export type Verdict = z.infer<typeof Verdict>;
export type Export = z.infer<typeof Export>;
export type Agent = z.infer<typeof Agent>;
export type CreatedAgent = z.infer<typeof CreatedAgent>;
export type Droplet = z.infer<typeof Droplet>;
export type Fleet = z.infer<typeof Fleet>;
export type FleetOptions = z.infer<typeof FleetOptions>;
export type FleetSettings = z.infer<typeof FleetSettings>;
export type ScaleResult = z.infer<typeof ScaleResult>;
export type ScannerSettings = z.infer<typeof ScannerSettings>;
export type OptOut = z.infer<typeof OptOut>;
export type AuditEntry = z.infer<typeof AuditEntry>;
export type Page<T> = { items: T[]; next_cursor: string | null };
