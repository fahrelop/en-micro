import { beforeEach, describe, expect, it } from "vitest";
import * as S from "@/lib/api/schemas";
import { handle, MOCK_API_KEY } from "./handler";
import { resetStore, type MockStore } from "./store";

let now = Date.parse("2026-12-11T12:00:00Z");
let st: MockStore;
const AUTH = { Authorization: `Bearer ${MOCK_API_KEY}` };

function req(method: string, path: string, body?: unknown, headers: Record<string, string> = AUTH) {
  const init: RequestInit = { method, headers: { ...headers } };
  if (body instanceof FormData) init.body = body;
  else if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] = "application/json";
  }
  return handle(new Request(`http://localhost/api/v1${path}`, init), st);
}
async function ok<T>(res: Response | Promise<Response>, status = 200): Promise<T> {
  const r = await res;
  const text = await r.text();
  expect(r.status, text).toBe(status);
  return (text ? JSON.parse(text) : undefined) as T;
}
const advance = (seconds: number) => {
  now += seconds * 1000;
};

beforeEach(() => {
  now = Date.parse("2026-12-11T12:00:00Z");
  st = resetStore(() => now);
});

describe("auth", () => {
  it("leaves /health public and protects everything else", async () => {
    await ok(req("GET", "/health", undefined, {}));
    const r = await req("GET", "/stats", undefined, {});
    expect(r.status).toBe(401);
    expect(S.ApiErrorBody.parse(await r.json()).error.code).toBe("unauthorized");
  });

  it("logs in with a session cookie and logs out", async () => {
    const bad = await req("POST", "/auth/login", { username: "admin", password: "nope" }, {});
    expect(bad.status).toBe(401);
    const res = await req("POST", "/auth/login", { username: "admin", password: "admin" }, {});
    expect(res.status).toBe(200);
    const cookie = res.headers.get("set-cookie")!;
    expect(cookie).toMatch(/^em_session=mock-[0-9a-f]+; Path=\/; HttpOnly/);
    const session = cookie.split(";")[0];
    expect(S.Me.parse(await ok(req("GET", "/auth/me", undefined, { cookie: session }))).user.username).toBe("admin");
    expect((await req("POST", "/auth/logout", undefined, { cookie: session })).status).toBe(204);
    expect((await req("GET", "/auth/me", undefined, { cookie: session })).status).toBe(401);
  });
});

describe("every read route matches the contract", () => {
  // The handler validates responses against the zod schemas and answers 500 on drift,
  // so a 200 here means the shape matches docs/api.md. We parse again to be explicit.
  const cases: [string, import("zod").ZodTypeAny][] = [
    ["/health", S.Health],
    ["/auth/me", S.Me],
    ["/stats", S.Stats],
    ["/datasets", S.page(S.Dataset)],
    ["/datasets?status=ready&q=org", S.page(S.Dataset)],
    ["/datasets/s3", S.page(S.S3Object)],
    ["/campaigns", S.page(S.Campaign)],
    ["/results?outcome=http_response&limit=10", S.page(S.ScanResult)],
    ["/wordpress?verdict=verified&version=6.6&limit=10", S.page(S.WordPressRow)],
    ["/wordpress/summary", S.WordPressSummary],
    ["/exports", S.page(S.Export)],
    ["/agents", S.page(S.Agent)],
    ["/fleet", S.Fleet],
    ["/fleet/options", S.FleetOptions],
    ["/settings", S.ScannerSettings],
    ["/optout", S.page(S.OptOut)],
    ["/audit", S.page(S.AuditEntry)],
  ];
  for (const [path, schema] of cases) {
    it(`GET ${path}`, async () => {
      schema.parse(await ok(req("GET", path)));
    });
  }

  it("detail routes", async () => {
    const ds = st.datasets[0];
    S.Dataset.parse(await ok(req("GET", `/datasets/${ds.id}`)));
    expect(S.DatasetSample.parse(await ok(req("GET", `/datasets/${ds.id}/sample?limit=5`))).domains.length).toBeLessThanOrEqual(5);
    const c = st.campaigns[0];
    S.Campaign.parse(await ok(req("GET", `/campaigns/${c.id}`)));
    expect(S.TimeSeries.parse(await ok(req("GET", `/campaigns/${c.id}/timeseries?minutes=30`))).points).toHaveLength(30);
    S.Export.parse(await ok(req("GET", `/exports/${st.exports[0].id}`)));
  });

  it("uses only outcome and verdict names from the Go code", async () => {
    const res = S.page(S.ScanResult).parse(await ok(req("GET", "/results?limit=500")));
    for (const r of res.items) {
      expect(S.OUTCOMES).toContain(r.outcome);
      if (r.wordpress) expect(S.VERDICTS).toContain(r.wordpress.verdict);
    }
  });

  it("404s unknown objects and routes with the error envelope", async () => {
    const r = await req("GET", "/campaigns/cp_nope");
    expect(r.status).toBe(404);
    expect(S.ApiErrorBody.parse(await r.json()).error.code).toBe("not_found");
    expect((await req("GET", "/nope")).status).toBe(404);
  });
});

describe("pagination", () => {
  it("walks cursors until next_cursor is null", async () => {
    const seen = new Set<string>();
    let cursor: string | null = null;
    let pages = 0;
    do {
      const q: string = cursor ? `&cursor=${cursor}` : "";
      const p = S.page(S.WordPressRow).parse(await ok(req("GET", `/wordpress?limit=500${q}`)));
      p.items.forEach((w) => seen.add(w.host));
      cursor = p.next_cursor;
      pages++;
    } while (cursor && pages < 10);
    expect(pages).toBe(4);
    expect(seen.size).toBe(2000);
  });

  it("caps limit at 500", async () => {
    const p = S.page(S.ScanResult).parse(await ok(req("GET", "/results?limit=9999")));
    expect(p.items).toHaveLength(500);
  });
});

describe("campaigns", () => {
  it("creates a queued campaign that starts, progresses and can be paused, resumed and stopped", async () => {
    const ds = st.datasets.find((d) => d.status === "ready")!;
    const c = S.Campaign.parse(await ok(req("POST", "/campaigns", { name: "t1", dataset_ids: [ds.id], options: { components: true, only_new: false } }), 201));
    expect(c.status).toBe("queued");
    expect(c.total).toBe(ds.domains);

    advance(3);
    let cur = S.Campaign.parse(await ok(req("GET", `/campaigns/${c.id}`)));
    expect(cur.status).toBe("running");
    advance(5);
    cur = S.Campaign.parse(await ok(req("GET", `/campaigns/${c.id}`)));
    expect(cur.done).toBeGreaterThan(0);
    expect(cur.done + cur.pending + cur.leased).toBe(cur.total);
    expect(Object.values(cur.outcomes).reduce((a, b) => a + b, 0)).toBe(cur.done);

    cur = S.Campaign.parse(await ok(req("POST", `/campaigns/${c.id}/pause`)));
    expect(cur.status).toBe("paused");
    const r = await req("POST", `/campaigns/${c.id}/pause`);
    expect(r.status).toBe(409);
    cur = S.Campaign.parse(await ok(req("POST", `/campaigns/${c.id}/resume`)));
    expect(cur.status).toBe("running");
    cur = S.Campaign.parse(await ok(req("POST", `/campaigns/${c.id}/stop`)));
    expect(cur.status).toBe("stopping");
    advance(4);
    cur = S.Campaign.parse(await ok(req("GET", `/campaigns/${c.id}`)));
    expect(cur.status).toBe("stopped");
    expect((await req("POST", `/campaigns/${c.id}/resume`)).status).toBe(409);
  });

  it("refuses datasets that are not ready", async () => {
    const importing = st.datasets.find((d) => d.status === "importing")!;
    const r = await req("POST", "/campaigns", { name: "x", dataset_ids: [importing.id], options: {} });
    expect(r.status).toBe(409);
  });

  it("completes when done reaches total", async () => {
    const c = st.campaigns.find((x) => x.status === "running")!;
    advance(24 * 3600);
    const cur = S.Campaign.parse(await ok(req("GET", `/campaigns/${c.id}`)));
    expect(cur.status).toBe("completed");
    expect(cur.done).toBe(cur.total);
    expect(cur.pending).toBe(0);
  });
});

describe("datasets", () => {
  const csv = "rank,domain\n1,Alpha.org\n2,beta.org\n3,beta.org\n4,not a domain\n5,https://gamma.co.id/path\n";

  it("previews a CSV and suggests the domain column", async () => {
    const fd = new FormData();
    fd.set("file", new File([csv], "list.csv", { type: "text/csv" }));
    const p = S.DatasetPreview.parse(await ok(req("POST", "/datasets/preview", fd)));
    expect(p.format).toBe("csv");
    expect(p.columns).toEqual(["rank", "domain"]);
    expect(p.suggested_column).toBe("domain");
    expect(p.rows[0]).toEqual(["1", "Alpha.org"]);
  });

  it("uploads, de-duplicates and becomes ready", async () => {
    const fd = new FormData();
    fd.set("file", new File([csv], "list.csv"));
    fd.set("name", "upload-test");
    fd.set("column", "domain");
    const d = S.Dataset.parse(await ok(req("POST", "/datasets/upload", fd), 202));
    expect(d).toMatchObject({ status: "importing", domains: 3, duplicates_removed: 1, invalid_rows: 1, source: "upload" });
    advance(5);
    expect(S.Dataset.parse(await ok(req("GET", `/datasets/${d.id}`))).status).toBe("ready");
  });

  it("reads gzip uploads", async () => {
    const gz = await new Response(new Blob(["a.org\nb.org\n"]).stream().pipeThrough(new CompressionStream("gzip"))).arrayBuffer();
    const fd = new FormData();
    fd.set("file", new File([gz], "list.txt.gz"));
    fd.set("name", "gz");
    const d = S.Dataset.parse(await ok(req("POST", "/datasets/upload", fd), 202));
    expect(d.domains).toBe(2);
  });

  it("refuses to delete a dataset used by an active campaign", async () => {
    const used = st.campaigns.find((c) => c.status === "running")!.dataset_ids[0];
    const r = await req("DELETE", `/datasets/${used}`);
    expect(r.status).toBe(409);
    const free = st.datasets.find((d) => d.status === "failed")!;
    expect((await req("DELETE", `/datasets/${free.id}`)).status).toBe(204);
  });

  it("imports from S3 once", async () => {
    const obj = st.s3.find((o) => !o.imported_dataset_id)!;
    S.Dataset.parse(await ok(req("POST", "/datasets/import-s3", { key: obj.key }), 202));
    expect((await req("POST", "/datasets/import-s3", { key: obj.key })).status).toBe(409);
  });
});

describe("fleet", () => {
  it("refuses creations over budget with budget_exceeded", async () => {
    const r = await req("POST", "/fleet/droplets", { count: 10, region: "sgp1", size: "c-8" });
    expect(r.status).toBe(409);
    expect(S.ApiErrorBody.parse(await r.json()).error.code).toBe("budget_exceeded");
  });

  it("refuses creations past the droplet limit with droplet_limit", async () => {
    await ok(req("PUT", "/fleet/settings", { budget_monthly_usd: 100000 }));
    const r = await req("POST", "/fleet/droplets", { count: 20, region: "sgp1", size: "c-2" });
    expect(S.ApiErrorBody.parse(await r.json()).error.code).toBe("droplet_limit");
  });

  it("creates a droplet that becomes active with an agent", async () => {
    const before = st.agents.length;
    const r = S.CreatedDroplets.parse(await ok(req("POST", "/fleet/droplets", { count: 1, region: "fra1", size: "c-2" }), 202));
    expect(r.droplets[0].status).toBe("new");
    advance(7);
    const f = S.Fleet.parse(await ok(req("GET", "/fleet")));
    const d = f.droplets.find((x) => x.id === r.droplets[0].id)!;
    expect(d.status).toBe("active");
    expect(d.agent?.online).toBe(true);
    expect(st.agents.length).toBe(before + 1);
  });

  it("scales down and removes agents", async () => {
    const r = S.ScaleResult.parse(await ok(req("POST", "/fleet/scale", { count: 4 }), 202));
    expect(r).toEqual({ creating: 0, deleting: 3 });
    const f = S.Fleet.parse(await ok(req("GET", "/fleet")));
    expect(f.droplets).toHaveLength(4);
    expect(st.agents.filter((a) => a.droplet_id !== null)).toHaveLength(4);
  });
});

describe("wordpress export", () => {
  it("streams CSV honouring the filters", async () => {
    const r = await req("GET", "/wordpress/export.csv?verdict=probable");
    expect(r.headers.get("content-type")).toMatch(/text\/csv/);
    const lines = (await r.text()).trim().split("\n");
    expect(lines[0]).toBe("host,verdict,version,components,ip,server,first_seen,last_seen");
    expect(lines.length - 1).toBe(st.wordpress.filter((w) => w.verdict === "probable").length);
    expect(lines.slice(1).every((l) => l.split(",")[1] === "probable")).toBe(true);
  });
});

describe("agents, settings, opt-out, audit", () => {
  it("creates a manual agent with a one-time token and revokes it", async () => {
    const r = S.CreatedAgent.parse(await ok(req("POST", "/agents", { name: "hetzner-01" }), 201));
    expect(r.token).toMatch(/^ema_/);
    expect((await req("DELETE", `/agents/${r.agent.id}`)).status).toBe(204);
    const audit = S.page(S.AuditEntry).parse(await ok(req("GET", "/audit")));
    expect(audit.items[0].action).toBe("agent.revoke");
  });

  it("validates settings", async () => {
    expect((await req("PUT", "/settings", { per_ip_limit: 0 })).status).toBe(400);
    const s = S.ScannerSettings.parse(await ok(req("PUT", "/settings", { per_ip_limit: 2 })));
    expect(s.per_ip_limit).toBe(2);
  });

  it("adds and removes opt-outs", async () => {
    expect((await req("POST", "/optout", { pattern: "not valid", reason: "" })).status).toBe(400);
    const o = S.OptOut.parse(await ok(req("POST", "/optout", { pattern: "*.Example.com", reason: "test" }), 201));
    expect(o.pattern).toBe("*.example.com");
    expect((await req("POST", "/optout", { pattern: "*.example.com" })).status).toBe(409);
    expect((await req("DELETE", `/optout/${o.id}`)).status).toBe(204);
  });
});

describe("controller rules mirrored by the mock", () => {
  it("rate-limits failed logins with 429 and Retry-After", async () => {
    for (let i = 0; i < 5; i++) expect((await req("POST", "/auth/login", { username: "admin", password: "x" }, {})).status).toBe(401);
    const r = await req("POST", "/auth/login", { username: "admin", password: "admin" }, {});
    expect(r.status).toBe(429);
    expect(Number(r.headers.get("retry-after"))).toBeGreaterThan(0);
    expect(S.ApiErrorBody.parse(await r.json()).error.code).toBe("rate_limited");
    advance(61);
    expect((await req("POST", "/auth/login", { username: "admin", password: "admin" }, {})).status).toBe(200);
  });

  it("refuses writes that are not JSON or multipart, and cross-site requests", async () => {
    const plain = await handle(
      new Request("http://localhost/api/v1/optout", { method: "POST", headers: { ...AUTH, "Content-Type": "text/plain" }, body: "x" }),
      st,
    );
    expect(plain.status).toBe(403);
    const cross = await handle(
      new Request("http://localhost/api/v1/campaigns/x/pause", { method: "POST", headers: { ...AUTH, "Sec-Fetch-Site": "cross-site" } }),
      st,
    );
    expect(cross.status).toBe(403);
    // Bodyless actions need no Content-Type.
    const c = st.campaigns.find((x) => x.status === "running")!;
    expect((await req("POST", `/campaigns/${c.id}/pause`)).status).toBe(200);
  });

  it("flags stuck droplets and surfaces autoscale errors", async () => {
    let f = S.Fleet.parse(await ok(req("GET", "/fleet")));
    expect(f.droplets.filter((d) => d.agent_stuck)).toHaveLength(1);
    expect(f.autoscale).toEqual({});
    st.autoscaleError = "droplet limit reached";
    f = S.Fleet.parse(await ok(req("GET", "/fleet")));
    expect(f.autoscale.last_error).toBe("droplet limit reached");
  });
});
