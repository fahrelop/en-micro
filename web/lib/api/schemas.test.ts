// Responses exactly as the Go controller serialises them (nil slices/maps -> null,
// numeric IDs, omitted fields). Captured from a real controller and from the Go structs.
import { describe, expect, it } from "vitest";
import * as S from "./schemas";

describe("schemas accept the Go controller's JSON", () => {
  it("stats and fleet with no billing data yet", () => {
    const stats = S.Stats.parse({
      agents: { online: 0, total: 0 }, campaigns: { paused: 0, running: 0 },
      fleet: { droplets: 0, hourly_cost_usd: 0, month_to_date_usd: null }, hosts_per_second: 0,
      http_responses_total: 0, outcomes_last_hour: {}, queue: { leased: 0, pending: 0 }, scanned_total: 0,
      wordpress: { probable: 0, verified: 0 },
    });
    expect(stats.fleet.month_to_date_usd).toBeNull();
    const fleet = S.Fleet.parse({
      configured: false, account: null, droplets: null,
      cost: { hourly_usd: 0, month_to_date_usd: null, projected_month_usd: 0, budget_monthly_usd: 600 },
      bandwidth: { pool_tb: 0, used_tb: 0, projected_tb: 0, note: "" }, autoscale: {},
      settings: { autoscale: false, min: 5, max: 8, default_region: "sgp1", default_size: "c-4", budget_monthly_usd: 600, hostname_domain: "", image: "ubuntu-24-04-x64", ssh_keys: null },
      at: "2026-12-11T15:06:32.064591026Z",
    });
    expect(fleet.droplets).toEqual([]);
    expect(fleet.settings.ssh_keys).toEqual([]);
  });

  it("numeric opt-out and audit IDs become strings", () => {
    const o = S.page(S.OptOut).parse({ items: [{ id: 7, pattern: "a.org", reason: null, created_at: "2026-12-11T00:00:00Z" }], next_cursor: null });
    expect(o.items[0].id).toBe("7");
    const a = S.page(S.AuditEntry).parse({ items: [{ id: 12, actor: "admin", action: "campaign.start", target: null, details: null, created_at: "2026-12-11T00:00:00Z" }], next_cursor: "" });
    expect(a.items[0].id).toBe("12");
    expect(a.next_cursor).toBeNull();
  });

  it("a new agent with no stats yet", () => {
    const ag = S.Agent.parse({
      id: "ag_1", name: "x", droplet_id: null, ip: null, version: null, online: false, last_heartbeat: null,
      hosts_per_second: 0, concurrency: null, cpu_percent: 0, mem_percent: 0, net_mbps: null, leased: 0, done: 0,
      created_at: "2026-12-11T00:00:00Z",
    });
    expect(ag.concurrency).toEqual({ dns: 0, http: 0 });
    expect(ag.net_mbps).toEqual({ rx: 0, tx: 0 });
  });

  it("results with null JSON columns, and with TLS facts", () => {
    const dead = S.ScanResult.parse({
      host: "a.invalid", campaign_id: "cp_1", outcome: "nxdomain", status: null, final_url: null, ip: null,
      headers: null, wordpress: null, timing: null, fetched_at: "2026-12-11T00:00:00Z", tls: null,
    });
    expect(dead.timing).toEqual({});
    const live = S.ScanResult.parse({
      host: "a.org", campaign_id: "cp_1", outcome: "http_response", status: 200, final_url: "https://a.org/", ip: "203.0.113.7",
      headers: { Server: "nginx" }, wordpress: { tech: "wordpress", verdict: "verified", version: "6.6.1", evidence: ["generator meta"] },
      timing: { dns_ms: 3, total_ms: 412 }, fetched_at: "2026-12-11T00:00:00Z",
      tls: { valid: false, problem: "expired", version: "TLS 1.3", subject: "a.org", issuer: "R11", not_after: "2026-01-01T00:00:00Z", sans: ["a.org"] },
    });
    expect(live.wordpress?.components).toEqual([]);
    expect(live.tls?.problem).toBe("expired");
  });

  it("datasets and inventory rows with nulls", () => {
    S.Dataset.parse({
      id: "ds_1", name: "x", source: "upload", status: "importing", domains: 0, duplicates_removed: 0, invalid_rows: 0, bytes: 10,
      sha256: null, s3_key: null, provenance: null, error: null, created_at: "2026-12-11T00:00:00Z", ready_at: null,
    });
    const w = S.WordPressRow.parse({
      host: "a.org", verdict: "probable", version: null, components: null, ip: null, server: null,
      first_seen: "2026-12-11T00:00:00Z", last_seen: "2026-12-11T00:00:00Z", campaign_id: null,
    });
    expect(w.components).toEqual([]);
  });
});
