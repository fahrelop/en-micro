// Runtime schemas for the Admin API v1 contract (docs/api.md).
// Field names follow the contract exactly (snake_case). lib/api/contract.live.test.ts
// validates a real controller's responses against these before every deploy.
import { z } from "zod";

const ts = z.string(); // RFC 3339 UTC
const tsOrNull = z.string().nullable();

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

export const OutcomeCounts = z.record(z.string(), z.number());

export const ApiErrorBody = z.object({
  error: z.object({ code: z.string(), message: z.string() }),
});

export const page = <T extends z.ZodTypeAny>(item: T) =>
  z.object({ items: z.array(item), next_cursor: z.string().nullable() });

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
  // month_to_date_usd is null when the DO token lacks the billing:read scope.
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
  sha256: z.string().nullable(), // null until the import is stored
  s3_key: z.string().nullable(),
  provenance: z.record(z.string(), z.unknown()),
  error: z.string().nullable(),
  created_at: ts,
  ready_at: tsOrNull,
});
export const DatasetPreview = z.object({
  format: z.string(),
  columns: z.array(z.string()),
  rows: z.array(z.array(z.string())),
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
export const DatasetSample = z.object({ domains: z.array(z.string()) });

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
  dataset_ids: z.array(z.string()),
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
  points: z.array(z.object({ t: ts, hosts_per_second: z.number(), wordpress_per_minute: z.number() })),
});

// Results & WordPress
export const Verdict = z.enum(VERDICTS);
export const WordPressFinding = z.object({
  verdict: Verdict,
  version: z.string().optional().nullable(),
  evidence: z.array(z.string()).optional(),
  components: z.array(z.string()).optional(),
});
// docs/api.md shows timing as {total_ms}; fetch.Result also has dns/connect/tls/ttfb.
export const Timing = z.object({
  dns_ms: z.number().optional(),
  connect_ms: z.number().optional(),
  tls_ms: z.number().optional(),
  ttfb_ms: z.number().optional(),
  total_ms: z.number().optional(),
});
// Certificate facts; scanning does not verify certificates (docs/api.md).
export const TLSInfo = z.object({
  valid: z.boolean(),
  problem: z.enum(["expired", "not_yet_valid", "hostname_mismatch", "self_signed"]).optional(),
  version: z.string(),
  subject: z.string().optional(),
  issuer: z.string().optional(),
  not_after: ts,
  sans: z.number().optional(),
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
  timing: Timing,
  tls: TLSInfo.nullable().optional(),
  fetched_at: ts,
});
export const WordPressRow = z.object({
  host: z.string(),
  verdict: Verdict,
  version: z.string().nullable(),
  components: z.array(z.string()),
  ip: z.string().nullable(),
  server: z.string().nullable(),
  first_seen: ts,
  last_seen: ts,
  campaign_id: z.string(),
});
export const WordPressSummary = z.object({
  total: z.number(),
  by_version: z.array(z.object({ version: z.string(), count: z.number() })),
  top_components: z.array(z.object({ name: z.string(), count: z.number() })),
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
export const NetMbps = z.object({ rx: z.number(), tx: z.number() });
export const Agent = z.object({
  id: z.string(),
  name: z.string(),
  droplet_id: z.number().nullable(),
  ip: z.string(),
  version: z.string(),
  online: z.boolean(),
  last_heartbeat: tsOrNull,
  hosts_per_second: z.number(),
  concurrency: z.object({ dns: z.number(), http: z.number() }),
  cpu_percent: z.number(),
  mem_percent: z.number(),
  net_mbps: NetMbps,
  leased: z.number(),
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
  // Older than 10 min and its agent is not online: offer "replace".
  agent_stuck: z.boolean().optional(),
});
export const FleetSettings = z.object({
  autoscale: z.boolean(),
  min: z.number(),
  max: z.number(),
  default_region: z.string(),
  default_size: z.string(),
  budget_monthly_usd: z.number(),
  hostname_domain: z.string(),
});
export const Fleet = z.object({
  configured: z.boolean(),
  account: z
    .object({ status: z.string(), droplet_limit: z.number(), email_verified: z.boolean() })
    .nullable(),
  droplets: z.array(Droplet),
  cost: z.object({
    hourly_usd: z.number(),
    month_to_date_usd: z.number().nullable(),
    projected_month_usd: z.number(),
    budget_monthly_usd: z.number(),
  }),
  bandwidth: z.object({ pool_tb: z.number(), used_tb: z.number(), projected_tb: z.number() }),
  error: z.string().optional(),
  autoscale: z
    .object({
      last_error: z.string().optional(),
      last_error_at: ts.optional(),
      next_attempt_at: ts.optional(),
    })
    .optional(),
  settings: FleetSettings,
});
export const FleetOptions = z.object({
  regions: z.array(z.object({ slug: z.string(), name: z.string(), available: z.boolean() })),
  sizes: z.array(
    z.object({
      slug: z.string(),
      vcpus: z.number(),
      memory_mb: z.number(),
      price_hourly_usd: z.number(),
      price_monthly_usd: z.number(),
      transfer_tb: z.number(),
      regions: z.array(z.string()),
    }),
  ),
});
export const CreatedDroplets = z.object({ droplets: z.array(Droplet) });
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
  id: z.string(),
  pattern: z.string(),
  reason: z.string().nullable(),
  created_at: ts,
});
export const AuditEntry = z.object({
  id: z.string(),
  actor: z.string(),
  action: z.string(),
  target: z.string().nullable(),
  details: z.unknown(),
  created_at: ts,
});

export type Health = z.infer<typeof Health>;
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
export type TLSInfo = z.infer<typeof TLSInfo>;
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
