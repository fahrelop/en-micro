// In-memory mock state. Running campaigns, importing datasets, new droplets and
// exports advance on every request (tick), so polling UIs look live.
import type * as T from "@/lib/api/schemas";
import { hash, hex, mulberry32, ulid } from "./rand";
import { iso, makeSeed, OUTCOME_WEIGHTS, REGIONS, SIZES, WP_PROBABLE_RATE, WP_VERIFIED_RATE } from "./seed";

/** Mock time runs this many times faster than real time for scan progress. */
export const SPEED = Number(process.env.EM_MOCK_SPEED ?? 20);

export type AuditInput = { action: string; target?: string | null; details?: unknown };

export class MockStore {
  now: () => number;
  rng = mulberry32(42);
  datasets: T.Dataset[];
  campaigns: T.Campaign[];
  s3: T.S3Object[];
  droplets: T.Droplet[];
  agents: T.Agent[];
  wordpress: T.WordPressRow[];
  results: T.ScanResult[];
  exports: T.Export[];
  optout: T.OptOut[];
  audit: T.AuditEntry[];
  sessions = new Set<string>();
  loginFails = new Map<string, number[]>();
  settings: T.ScannerSettings = {
    user_agent: "InternetMapBot/0.1 (+https://scan.example.com/info)",
    info_url: "https://scan.example.com/info",
    abuse_email: "abuse@scan.example.com",
    per_ip_limit: 4,
    timeout_ms: 8000,
    max_body_kb: 64,
  };
  fleetSettings: T.FleetSettings = {
    autoscale: false, min: 5, max: 8, default_region: "sgp1", default_size: "c-4",
    budget_monthly_usd: 600, hostname_domain: "scan.example.com",
  };
  fleetConfigured = true;
  /** Set while autoscale is failing; surfaced in GET /fleet like the controller does. */
  autoscaleError: string | null = null;
  dropletLimit = 25;
  monthToDateUSD = 92.1;
  bandwidthUsedTB = 4.2;
  baseScanned = 18_400_231 - 8_000_000;
  baseHTTP = 6_120_044 - 2_600_000;
  /** When an object entered a transitional state, for timed transitions. */
  since = new Map<string, number>();
  private last: number;

  constructor(now: () => number = Date.now) {
    this.now = now;
    const t = now();
    this.last = t;
    const seed = makeSeed(t);
    this.datasets = seed.datasets;
    this.campaigns = seed.campaigns;
    this.s3 = seed.s3;
    this.droplets = seed.droplets;
    this.agents = seed.agents;
    this.wordpress = seed.wordpress;
    this.results = seed.results;
    this.since.set(this.datasets[4].id, t);
    this.exports = [
      {
        id: "ex_01JFAEXPORT000000000000001", kind: "wordpress-all-time", status: "verified", domains: 1_198_002,
        bytes: 9_120_331, sha256: hex(this.rng, 64), s3_key: "internet-map/exports/wordpress-all-time/2026-12-10.txt.gz",
        error: null, created_at: iso(t - 26 * 3600_000), finished_at: iso(t - 26 * 3600_000 + 180_000),
      },
      {
        id: "ex_01JFAEXPORT000000000000002", kind: "wordpress-all-time", status: "failed", domains: null, bytes: null,
        sha256: null, s3_key: null, error: "s3: upload checksum mismatch (retry)", created_at: iso(t - 50 * 3600_000),
        finished_at: iso(t - 50 * 3600_000 + 60_000),
      },
    ];
    this.optout = [
      { id: "oo_01JFBOPTOUT0000000000001", pattern: "example-bank.co.id", reason: "owner request via abuse@", created_at: iso(t - 9 * 86400_000) },
      { id: "oo_01JFBOPTOUT0000000000002", pattern: "*.go.id", reason: "government domains excluded by policy", created_at: iso(t - 20 * 86400_000) },
    ];
    this.audit = [];
    const seedAudit: [number, string, string | null][] = [
      [20 * 86400, "optout.create", "*.go.id"],
      [9 * 86400, "optout.create", "example-bank.co.id"],
      [5 * 86400, "campaign.start", this.campaigns[2].id],
      [3 * 86400, "campaign.start", this.campaigns[4].id],
      [2 * 86400, "campaign.start", this.campaigns[3].id],
      [36 * 3600, "campaign.stop", this.campaigns[3].id],
      [26 * 3600, "export.create", "ex_01JFAEXPORT000000000000001"],
      [7200, "campaign.start", this.campaigns[0].id],
      [5400, "campaign.pause", this.campaigns[1].id],
    ];
    for (const [ago, action, target] of seedAudit) this.log({ action, target }, t - ago * 1000);
  }

  id(prefix: string) {
    return ulid(this.rng, prefix);
  }

  log(a: AuditInput, at = this.now()) {
    this.audit.unshift({
      id: this.id("au"), actor: "admin", action: a.action, target: a.target ?? null,
      details: a.details ?? {}, created_at: iso(at),
    });
  }

  /** Advances live state to now. */
  tick() {
    const t = this.now();
    const dt = Math.max(0, (t - this.last) / 1000);
    this.last = t;
    const age = (id: string) => (t - (this.since.get(id) ?? t)) / 1000;

    for (const d of this.datasets) {
      if (d.status === "importing" && age(d.id) > 4) {
        d.status = "ready";
        d.ready_at = iso(t);
        this.since.delete(d.id);
      }
    }

    const onlineAgents = this.agents.filter((a) => a.online);
    const fleetHPS = onlineAgents.reduce((s, a) => s + a.hosts_per_second, 0);
    for (const c of this.campaigns) {
      if (c.status === "queued" && age(c.id) > 2) {
        c.status = "running";
        c.started_at = iso(t);
        this.since.delete(c.id);
      }
      if (c.status === "stopping" && age(c.id) > 3) {
        c.status = "stopped";
        c.finished_at = iso(t);
        c.leased = 0;
        c.pending = c.total - c.done;
        this.since.delete(c.id);
      }
      if (c.status !== "running") {
        c.hosts_per_second = 0;
        c.eta_seconds = null;
        continue;
      }
      const jitter = 0.92 + 0.16 * ((hash(c.id + Math.floor(t / 3000)) % 1000) / 1000);
      const hps = Math.max(50, fleetHPS || 790) * jitter;
      const step = Math.min(c.total - c.done, Math.round(hps * dt * SPEED));
      this.advance(c, step);
      c.hosts_per_second = Math.round(hps * 10) / 10;
      c.leased = Math.min(41_000, c.total - c.done);
      c.pending = c.total - c.done - c.leased;
      c.eta_seconds = Math.round((c.total - c.done) / (hps * SPEED));
      if (c.done >= c.total) {
        c.status = "completed";
        c.finished_at = iso(t);
        c.leased = 0;
        c.pending = 0;
        c.hosts_per_second = 0;
        c.eta_seconds = null;
      }
    }

    // Agents and droplets: heartbeats and a bit of jitter.
    for (const a of this.agents) {
      if (!a.online) continue;
      const n = (hash(a.id + Math.floor(t / 2500)) % 1000) / 1000;
      a.last_heartbeat = iso(t - Math.round(n * 3000));
      a.hosts_per_second = Math.round((120 + 30 * n) * 10) / 10;
      a.cpu_percent = Math.round((60 + 25 * n) * 10) / 10;
      a.net_mbps = { rx: Math.round((110 + 40 * n) * 10) / 10, tx: Math.round((6 + 4 * n) * 10) / 10 };
    }
    for (const d of this.droplets) {
      if (d.status === "new" && age(`do_${d.id}`) > 6) {
        d.status = "active";
        d.ip = `203.0.113.${(d.id % 200) + 30}`;
        const agent: T.Agent = {
          id: this.id("ag"), name: d.name.split(".")[0], droplet_id: d.id, ip: d.ip, version: "0.1.0", online: true,
          last_heartbeat: iso(t), hosts_per_second: 130, concurrency: { dns: 2048, http: 768 }, cpu_percent: 40,
          mem_percent: 30, net_mbps: { rx: 90, tx: 5 }, leased: 2048,
        };
        this.agents.push(agent);
        this.since.delete(`do_${d.id}`);
      }
      const ag = this.agents.find((a) => a.droplet_id === d.id);
      d.agent = ag
        ? { id: ag.id, online: ag.online, hosts_per_second: ag.hosts_per_second, cpu_percent: ag.cpu_percent, net_mbps: ag.net_mbps }
        : null;
    }
    this.monthToDateUSD += (this.hourlyCost() * dt) / 3600;
    this.bandwidthUsedTB += (this.droplets.length * 0.00002 * dt);

    for (const e of this.exports) {
      if (e.status === "running" && age(e.id) > 5) {
        e.status = "verified";
        e.domains = this.wordpress.length;
        e.bytes = this.wordpress.length * 19;
        e.sha256 = hex(this.rng, 64);
        e.s3_key = `internet-map/exports/wordpress-all-time/${iso(t).slice(0, 10)}-${e.id.slice(-6).toLowerCase()}.txt.gz`;
        e.finished_at = iso(t);
        this.since.delete(e.id);
      }
    }
  }

  private advance(c: T.Campaign, step: number) {
    if (step <= 0) return;
    c.done += step;
    let left = step;
    const keys = Object.keys(OUTCOME_WEIGHTS) as (keyof typeof OUTCOME_WEIGHTS)[];
    keys.forEach((k, i) => {
      const v = i === keys.length - 1 ? left : Math.min(left, Math.round(step * OUTCOME_WEIGHTS[k]));
      c.outcomes[k] = (c.outcomes[k] ?? 0) + v;
      left -= v;
    });
    const http = Math.round(step * OUTCOME_WEIGHTS.http_response);
    c.wordpress.verified += Math.round(http * WP_VERIFIED_RATE);
    c.wordpress.probable += Math.round(http * WP_PROBABLE_RATE);
  }

  hourlyCost() {
    return this.droplets.reduce((s, d) => s + d.price_hourly_usd, 0);
  }

  stats(): T.Stats {
    const sumDone = this.campaigns.reduce((s, c) => s + c.done, 0);
    const sumHTTP = this.campaigns.reduce((s, c) => s + (c.outcomes.http_response ?? 0), 0);
    const running = this.campaigns.filter((c) => c.status === "running");
    const hps = running.reduce((s, c) => s + c.hosts_per_second, 0);
    const perHour = Math.round(hps * 3600);
    const outcomes: Record<string, number> = {};
    for (const [k, w] of Object.entries(OUTCOME_WEIGHTS)) outcomes[k] = Math.round(perHour * w);
    return {
      hosts_per_second: Math.round(hps * 10) / 10,
      scanned_total: this.baseScanned + sumDone,
      http_responses_total: this.baseHTTP + sumHTTP,
      wordpress: {
        verified: this.campaigns.reduce((s, c) => s + c.wordpress.verified, 0),
        probable: this.campaigns.reduce((s, c) => s + c.wordpress.probable, 0),
      },
      campaigns: { running: running.length, paused: this.campaigns.filter((c) => c.status === "paused").length },
      agents: { online: this.agents.filter((a) => a.online).length, total: this.agents.length },
      queue: {
        pending: this.campaigns.filter((c) => ["running", "paused", "queued"].includes(c.status)).reduce((s, c) => s + c.pending, 0),
        leased: running.reduce((s, c) => s + c.leased, 0),
      },
      fleet: {
        droplets: this.droplets.length,
        hourly_cost_usd: Math.round(this.hourlyCost() * 1000) / 1000,
        month_to_date_usd: Math.round(this.monthToDateUSD * 100) / 100,
      },
      outcomes_last_hour: outcomes,
    };
  }

  fleet(): T.Fleet {
    const hourly = this.hourlyCost();
    const mtd = Math.round(this.monthToDateUSD * 100) / 100;
    const d = new Date(this.now());
    const daysInMonth = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 0)).getUTCDate();
    const hoursLeft = (daysInMonth - d.getUTCDate()) * 24 + (24 - d.getUTCHours());
    const poolTB = this.droplets.reduce((s, x) => s + x.transfer_tb, 0);
    return {
      configured: this.fleetConfigured,
      account: this.fleetConfigured ? { status: "active", droplet_limit: this.dropletLimit, email_verified: true } : null,
      droplets: this.fleetConfigured ? this.droplets : [],
      cost: {
        hourly_usd: Math.round(hourly * 1000) / 1000,
        month_to_date_usd: mtd,
        projected_month_usd: Math.round(mtd + hourly * hoursLeft),
        budget_monthly_usd: this.fleetSettings.budget_monthly_usd,
      },
      bandwidth: {
        pool_tb: poolTB,
        used_tb: Math.round(this.bandwidthUsedTB * 100) / 100,
        projected_tb: Math.round((this.bandwidthUsedTB / Math.max(1, d.getUTCDate())) * daysInMonth * 10) / 10,
      },
      autoscale: this.autoscaleError
        ? { last_error: this.autoscaleError, last_error_at: iso(this.now() - 4 * 60_000), next_attempt_at: iso(this.now() + 4 * 60_000) }
        : {},
      settings: this.fleetSettings,
    };
  }

  /** Projected month cost if `extraHourly` were added now. */
  projectedWith(extraHourly: number) {
    const f = this.fleet();
    const d = new Date(this.now());
    const daysInMonth = new Date(Date.UTC(d.getUTCFullYear(), d.getUTCMonth() + 1, 0)).getUTCDate();
    const hoursLeft = (daysInMonth - d.getUTCDate()) * 24 + (24 - d.getUTCHours());
    return f.cost.projected_month_usd + extraHourly * hoursLeft;
  }

  newDroplet(region: string, size: string): T.Droplet {
    const sz = SIZES.find((s) => s.slug === size)!;
    const n = String(this.droplets.filter((d) => d.region === region).length + 1).padStart(2, "0");
    const id = 4_123_500 + Math.floor(this.rng() * 400_000);
    const d: T.Droplet = {
      id, name: `em-agent-${region}-${n}.${this.fleetSettings.hostname_domain}`, region, size, status: "new", ip: null,
      created_at: iso(this.now()), price_hourly_usd: sz.price_hourly_usd, transfer_tb: sz.transfer_tb, agent: null,
      agent_stuck: false,
    };
    this.since.set(`do_${id}`, this.now());
    return d;
  }

  timeseries(c: T.Campaign, minutes: number): T.TimeSeries {
    const t = this.now();
    const end = Math.floor(t / 60_000) * 60_000;
    const started = c.started_at ? Date.parse(c.started_at) : Infinity;
    const finished = c.finished_at ? Date.parse(c.finished_at) : Infinity;
    const base = c.status === "running" ? c.hosts_per_second || 790 : 790;
    const points = [];
    for (let i = minutes - 1; i >= 0; i--) {
      const at = end - i * 60_000;
      const active = at + 60_000 > started && at <= finished && !(c.status === "paused" && i < 20);
      const n = (hash(c.id + at) % 1000) / 1000;
      const hps = active ? Math.round(base * (0.85 + 0.3 * n) * 10) / 10 : 0;
      points.push({
        t: iso(at), hosts_per_second: hps,
        wordpress_per_minute: Math.round(hps * 60 * OUTCOME_WEIGHTS.http_response * (WP_VERIFIED_RATE + WP_PROBABLE_RATE)),
      });
    }
    return { points };
  }

  regions = REGIONS;
  sizes = SIZES;
}

const g = globalThis as unknown as { __emMockStore?: MockStore };
/** One store per server process (survives Next.js dev module reloads). */
export function getStore(): MockStore {
  if (!g.__emMockStore) g.__emMockStore = new MockStore();
  return g.__emMockStore;
}
export function resetStore(now?: () => number) {
  g.__emMockStore = new MockStore(now);
  return g.__emMockStore;
}
