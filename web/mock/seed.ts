// Deterministic seed data shaped exactly like docs/api.md records.
import type * as T from "@/lib/api/schemas";
import { hex, int, mulberry32, pick, weighted, type Rng } from "./rand";

export const OUTCOME_WEIGHTS = {
  http_response: 0.33,
  nxdomain: 0.55,
  timeout: 0.03,
  dns_temporary: 0.02,
  transport: 0.03,
  tls: 0.02,
  invalid: 0.01,
  blocked: 0.005,
  redirect_limit: 0.003,
  rate_limited: 0.002,
} as const;
export const WP_VERIFIED_RATE = 0.17; // of http responses
export const WP_PROBABLE_RATE = 0.013;

export const REGIONS = [
  { slug: "sgp1", name: "Singapore 1", available: true },
  { slug: "blr1", name: "Bangalore 1", available: true },
  { slug: "fra1", name: "Frankfurt 1", available: true },
  { slug: "ams3", name: "Amsterdam 3", available: true },
  { slug: "nyc3", name: "New York 3", available: true },
  { slug: "syd1", name: "Sydney 1", available: false },
];
export const SIZES = [
  { slug: "c-2", vcpus: 2, memory_mb: 4096, price_hourly_usd: 0.0625, price_monthly_usd: 42, transfer_tb: 4 },
  { slug: "c-4", vcpus: 4, memory_mb: 8192, price_hourly_usd: 0.125, price_monthly_usd: 84, transfer_tb: 5 },
  { slug: "c-8", vcpus: 8, memory_mb: 16384, price_hourly_usd: 0.25, price_monthly_usd: 168, transfer_tb: 6 },
].map((s) => ({ ...s, regions: REGIONS.filter((r) => r.available).map((r) => r.slug) }));

const WORDS = [
  "alpha", "batik", "candi", "delta", "emas", "fajar", "garuda", "harbor", "indah", "jaya",
  "kopi", "lotus", "merapi", "nusa", "orchid", "pelangi", "quartz", "rimba", "sinar", "tropika",
  "ufuk", "vista", "warung", "xenon", "yasmin", "zamrud", "atlas", "bumi", "cahaya", "dunia",
  "pixel", "studio", "shop", "media", "travel", "clinic", "school", "kitchen", "garden", "tech",
];
const TLDS = ["com", "org", "net", "id", "co.id", "or.id", "sg", "my", "io", "de", "nl", "com.au"];
const PLUGINS = [
  "woocommerce", "elementor", "contact-form-7", "yoast-seo", "jetpack", "wpforms-lite", "akismet",
  "litespeed-cache", "wordfence", "really-simple-ssl", "classic-editor", "revslider", "wp-rocket",
];
const THEMES = ["astra", "hello-elementor", "generatepress", "oceanwp", "divi", "twentytwentyfour", "kadence"];
const WP_VERSIONS = ["6.7.1", "6.7", "6.6.2", "6.6.1", "6.5.5", "6.4.5", "6.3.5", "6.2.6", "5.9.10", "5.8.10", "4.9.26"];
const SERVERS = ["nginx", "Apache", "LiteSpeed", "cloudflare", "openresty", "Apache/2.4.58 (Ubuntu)", "Microsoft-IIS/10.0"];
const EVIDENCE = ["generator meta", "REST API Link header", "REST API link tag", "wp-content resource", "wp-includes resource", "X-Pingback xmlrpc header"];

export function domain(r: Rng): string {
  const a = pick(r, WORDS);
  const b = r() < 0.6 ? pick(r, WORDS) : String(int(r, 1, 99));
  return `${a}${r() < 0.3 ? "-" : ""}${b}.${pick(r, TLDS)}`;
}
export const ip = (r: Rng) => `${pick(r, [203, 198, 192, 103, 45, 172])}.${int(r, 0, 255)}.${int(r, 0, 255)}.${int(r, 1, 254)}`;
export const iso = (ms: number) => new Date(ms).toISOString().replace(/\.\d{3}Z$/, "Z");

function components(r: Rng): string[] {
  const out = new Set<string>();
  const n = int(r, 0, 5);
  for (let i = 0; i < n; i++) out.add(`plugin:${pick(r, PLUGINS)}`);
  if (r() < 0.8) out.add(`theme:${pick(r, THEMES)}`);
  return [...out].sort();
}

export function splitOutcomes(r: Rng, n: number): Record<string, number> {
  const out: Record<string, number> = {};
  let left = n;
  const entries = Object.entries(OUTCOME_WEIGHTS);
  entries.forEach(([k, w], i) => {
    const v = i === entries.length - 1 ? left : Math.min(left, Math.round(n * w * (0.9 + r() * 0.2)));
    out[k] = v;
    left -= v;
  });
  return out;
}

export type Seed = ReturnType<typeof makeSeed>;

export function makeSeed(now: number) {
  const r = mulberry32(20261211);
  const H = 3600_000;
  const D = 24 * H;

  const ds = (
    id: string, name: string, source: T.Dataset["source"], status: T.Dataset["status"], domains: number,
    createdAgo: number, provenance: Record<string, unknown>, error: string | null = null,
  ): T.Dataset => {
    const sha = hex(r, 64);
    return {
      id, name, source, status, domains,
      duplicates_removed: status === "failed" ? 0 : Math.round(domains * 0.00008),
      invalid_rows: status === "failed" ? 0 : int(r, 0, 120),
      bytes: Math.round(domains * 13.2),
      sha256: sha,
      s3_key: `internet-map/datasets/${sha}/${name}.txt.gz`,
      provenance, error,
      created_at: iso(now - createdAgo),
      ready_at: status === "ready" ? iso(now - createdAgo + 250_000) : null,
    };
  };
  const datasets: T.Dataset[] = [
    ds("ds_01JF7ORGZONE2026120000001", "org-zone-2026-12", "s3", "ready", 12_250_000, 30 * H, { filename: "org.txt.gz" }),
    ds("ds_01JF7IDZONE20261200000002", "id-ccTLD-2026-12", "upload", "ready", 1_340_552, 50 * H, { filename: "id-domains.csv", column: "domain" }),
    ds("ds_01JF7TRANCO1M000000000003", "tranco-top-1m", "feed", "ready", 1_000_000, 6 * D, { url: "https://tranco-list.eu/top-1m.csv.zip" }),
    ds("ds_01JF7CTLOG202612000000004", "ct-new-names-week49", "ct", "ready", 4_812_311, 3 * D, { logs: ["argon2026", "xenon2026"] }),
    ds("ds_01JF7CCRAWL2026460000005", "commoncrawl-cc-main-2026-46", "commoncrawl", "importing", 38_000_000, 0.3 * H, { crawl: "CC-MAIN-2026-46" }),
    ds("ds_01JF7SGLIST20261100000006", "sg-business-list", "upload", "failed", 0, 9 * D, { filename: "sg.xlsx" }, "unsupported format: .xlsx (use .txt, .csv or .gz)"),
  ];

  const camp = (
    id: string, name: string, status: T.Campaign["status"], dataset_ids: string[], doneFrac: number,
    hps: number, createdAgo: number, opts: T.CampaignOptions,
  ): T.Campaign => {
    const total = dataset_ids.reduce((s, d) => s + (datasets.find((x) => x.id === d)?.domains ?? 0), 0);
    const done = Math.round(total * doneFrac);
    const outcomes = splitOutcomes(r, done);
    const http = outcomes.http_response ?? 0;
    const live = status === "running";
    return {
      id, name, status, dataset_ids, options: opts, total, done,
      pending: total - done - (live ? 41_000 : 0), leased: live ? 41_000 : 0,
      outcomes,
      wordpress: { verified: Math.round(http * WP_VERIFIED_RATE), probable: Math.round(http * WP_PROBABLE_RATE) },
      hosts_per_second: live ? hps : 0,
      eta_seconds: live ? Math.round((total - done) / hps) : null,
      created_at: iso(now - createdAgo),
      started_at: status === "queued" ? null : iso(now - createdAgo + 60_000),
      finished_at: ["completed", "stopped", "failed"].includes(status) ? iso(now - createdAgo / 3) : null,
    };
  };
  const campaigns: T.Campaign[] = [
    camp("cp_01JF8ORGWPPASS1000000001", "org WP pass 1", "running", [datasets[0].id], 0.253, 790.2, 2 * H, { components: true, only_new: false }),
    camp("cp_01JF8IDCCTLDWP0000000002", "id ccTLD WP", "paused", [datasets[1].id], 0.61, 0, 26 * H, { components: true, only_new: false }),
    camp("cp_01JF8TRANCOBASELINE00003", "tranco baseline", "completed", [datasets[2].id], 1, 0, 5 * D, { components: false, only_new: false }),
    camp("cp_01JF8CTWEEK4900000000004", "CT week 49 new names", "stopped", [datasets[3].id], 0.18, 0, 2 * D, { components: true, only_new: true }),
    camp("cp_01JF8CTRETRY000000000005", "CT retry (DNS outage)", "failed", [datasets[3].id], 0.02, 0, 3 * D, { components: false, only_new: true }),
  ];

  const s3: T.S3Object[] = [
    ...datasets.filter((d) => d.status !== "failed").map((d) => ({
      key: d.s3_key ?? "", name: `${d.name}.txt.gz`, bytes: d.bytes, format: "txt", compressed: true,
      last_modified: d.created_at, imported_dataset_id: d.id,
    })),
    { key: "internet-map/datasets/inbox/com-zone-2026-12.txt.gz", name: "com-zone-2026-12.txt.gz", bytes: 1_820_331_004, format: "txt", compressed: true, last_modified: iso(now - 4 * H), imported_dataset_id: null },
    { key: "internet-map/datasets/inbox/my-sme-directory.csv", name: "my-sme-directory.csv", bytes: 8_204_112, format: "csv", compressed: false, last_modified: iso(now - 2 * D), imported_dataset_id: null },
    { key: "internet-map/datasets/inbox/au-gov-list.txt", name: "au-gov-list.txt", bytes: 402_118, format: "txt", compressed: false, last_modified: iso(now - 8 * D), imported_dataset_id: null },
  ];

  // Fleet: six droplets, each with an agent; plus one manual agent that is offline.
  const droplets: T.Droplet[] = [];
  const agents: T.Agent[] = [];
  const regionsFor = ["sgp1", "sgp1", "sgp1", "blr1", "blr1", "fra1"];
  regionsFor.forEach((region, i) => {
    const n = String(i + 1).padStart(2, "0");
    const id = 4_123_450 + i;
    const agentId = `ag_01JF9DROPLET${n}00000000000`;
    const hps = 120 + r() * 30;
    const cpu = 60 + r() * 25;
    const net = { rx: 110 + r() * 40, tx: 6 + r() * 4 };
    const dIP = `203.0.113.${10 + i}`;
    droplets.push({
      id, name: `em-agent-${region}-${n}.scan.example.com`, region, size: "c-4", status: "active", ip: dIP,
      created_at: iso(now - (4 + i) * D), price_hourly_usd: 0.125, transfer_tb: 5,
      agent: { id: agentId, online: true, hosts_per_second: hps, cpu_percent: cpu, net_mbps: net },
      agent_stuck: false,
    });
    agents.push({
      id: agentId, name: `em-agent-${region}-${n}`, droplet_id: id, ip: dIP, version: "0.1.0", online: true,
      last_heartbeat: iso(now - 2000), hosts_per_second: hps, concurrency: { dns: 2048, http: 768 },
      cpu_percent: cpu, mem_percent: 35 + r() * 15, net_mbps: net, leased: 4096 + int(r, 0, 2000),
    });
  });
  // A droplet whose agent never came up (cloud-init failed): the controller flags it as stuck.
  droplets.push({
    id: 4_123_456, name: "em-agent-fra1-07.scan.example.com", region: "fra1", size: "c-4", status: "active", ip: "203.0.113.16",
    created_at: iso(now - 40 * 60_000), price_hourly_usd: 0.125, transfer_tb: 5, agent: null, agent_stuck: true,
  });
  agents.push({
    id: "ag_01JF9MANUALHETZNER0000001", name: "hetzner-fsn-test", droplet_id: null, ip: "198.51.100.23", version: "0.0.9",
    online: false, last_heartbeat: iso(now - 3 * H), hosts_per_second: 0, concurrency: { dns: 1024, http: 256 },
    cpu_percent: 0, mem_percent: 0, net_mbps: { rx: 0, tx: 0 }, leased: 0,
  });

  // WordPress inventory sample and results sample.
  const wordpress: T.WordPressRow[] = [];
  const seen = new Set<string>();
  while (wordpress.length < 2000) {
    const host = domain(r);
    if (seen.has(host)) continue;
    seen.add(host);
    const verified = r() < 0.93;
    const first = now - int(r, 1, 40) * D;
    wordpress.push({
      host, verdict: verified ? "verified" : "probable",
      version: verified && r() < 0.85 ? weighted(r, Object.fromEntries(WP_VERSIONS.map((v, i) => [v, 12 - i]))) : null,
      components: components(r), ip: ip(r), server: r() < 0.9 ? pick(r, SERVERS) : null,
      first_seen: iso(first), last_seen: iso(first + Math.round(r() * (now - first))),
      campaign_id: pick(r, campaigns.slice(0, 3)).id,
    });
  }

  const results: T.ScanResult[] = [];
  for (let i = 0; i < 5000; i++) {
    const outcome = weighted(r, OUTCOME_WEIGHTS);
    const camp = pick(r, campaigns.slice(0, 4));
    const http = outcome === "http_response";
    const dns = 2 + r() * 40;
    const host = http && r() < 0.2 ? wordpress[int(r, 0, wordpress.length - 1)].host : domain(r);
    const wp = wordpress.find((w) => w.host === host);
    const res: T.ScanResult = {
      host, campaign_id: camp.id, outcome,
      status: http ? Number(weighted(r, { "200": 80, "301": 4, "403": 6, "404": 4, "500": 3, "503": 3 })) : null,
      final_url: http ? `https://${host}/` : null,
      ip: outcome === "nxdomain" || outcome === "invalid" ? null : ip(r),
      headers: http ? { Server: pick(r, SERVERS), "Content-Type": "text/html; charset=UTF-8" } : null,
      wordpress: http
        ? wp
          ? { verdict: wp.verdict, version: wp.version, evidence: [pick(r, EVIDENCE), pick(r, EVIDENCE)].filter((v, j, a) => a.indexOf(v) === j), components: wp.components }
          : { verdict: "no_evidence", evidence: [], components: [] }
        : null,
      timing: http
        ? (() => {
            const connect = 10 + r() * 120, tls = 20 + r() * 150, ttfb = 40 + r() * 600;
            return { dns_ms: round(dns), connect_ms: round(connect), tls_ms: round(tls), ttfb_ms: round(ttfb), total_ms: round(dns + connect + tls + ttfb + r() * 50) };
          })()
        : { dns_ms: round(dns), total_ms: round(outcome === "timeout" ? 8000 + dns : dns) },
      tls: http
        ? (() => {
            const problem = weighted(r, { ok: 90, expired: 4, hostname_mismatch: 3, self_signed: 2, not_yet_valid: 1 });
            return {
              valid: problem === "ok",
              ...(problem === "ok" ? {} : { problem }),
              version: r() < 0.8 ? "TLS 1.3" : "TLS 1.2",
              subject: host,
              issuer: pick(r, ["R11", "R10", "E6", "Sectigo RSA Domain Validation Secure Server CA", "GTS CA 1P5", "cPanel, Inc. Certification Authority"]),
              not_after: iso(now + (problem === "expired" ? -int(r, 1, 200) : int(r, 5, 85)) * D),
              sans: [host, `www.${host}`],
            };
          })()
        : null,
      fetched_at: iso(now - int(r, 0, 48 * 3600) * 1000),
    };
    results.push(res);
  }
  results.sort((a, b) => b.fetched_at.localeCompare(a.fetched_at));

  return { datasets, campaigns, s3, droplets, agents, wordpress, results };
}

const round = (x: number) => Math.round(x * 10) / 10;
