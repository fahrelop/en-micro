// Mock Admin API v1 (docs/api.md). Framework-agnostic: Request in, Response out.
import * as S from "@/lib/api/schemas";
import type { z } from "zod";
import { iso } from "./seed";
import { getStore, type MockStore } from "./store";
import { hex } from "./rand";

const USER = process.env.EM_MOCK_USER ?? "admin";
const PASS = process.env.EM_MOCK_PASS ?? "admin";
export const MOCK_API_KEY = process.env.EM_MOCK_API_KEY ?? "em_mock_admin_key";
const COOKIE = "em_session";
/** Validate every response against the contract schemas (on by default; tests rely on it). */
const VALIDATE = process.env.EM_MOCK_VALIDATE !== "0";

class HttpError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
  }
}
class RateLimited extends Error {
  constructor(public seconds: number) {
    super("too many failed logins; try again later");
  }
}
const bad = (m: string) => new HttpError(400, "bad_request", m);
const notFound = (what: string) => new HttpError(404, "not_found", `${what} not found`);
const conflict = (code: string, m: string) => new HttpError(409, code, m);

function json(data: unknown, status = 200, schema?: z.ZodTypeAny, headers: Record<string, string> = {}) {
  if (VALIDATE && schema) {
    const r = schema.safeParse(data);
    if (!r.success) {
      return json({ error: { code: "internal", message: `mock response violates contract: ${r.error.message}` } }, 500);
    }
  }
  return new Response(JSON.stringify(data), { status, headers: { "Content-Type": "application/json", ...headers } });
}
const noContent = (headers: Record<string, string> = {}) => new Response(null, { status: 204, headers });

function paginate<T>(items: T[], url: URL) {
  const limit = Math.min(500, Math.max(1, Number(url.searchParams.get("limit") ?? 50) || 50));
  const off = Math.max(0, Number(url.searchParams.get("cursor") ?? 0) || 0);
  const slice = items.slice(off, off + limit);
  return { items: slice, next_cursor: off + limit < items.length ? String(off + limit) : null };
}

async function body(req: Request): Promise<Record<string, unknown>> {
  try {
    const b = await req.json();
    if (b && typeof b === "object" && !Array.isArray(b)) return b as Record<string, unknown>;
  } catch {
    /* fallthrough */
  }
  throw bad("expected a JSON object body");
}
const str = (v: unknown) => (typeof v === "string" ? v.trim() : "");

function cookieValue(req: Request, name: string) {
  const c = req.headers.get("cookie") ?? "";
  for (const part of c.split(";")) {
    const [k, ...v] = part.trim().split("=");
    if (k === name) return decodeURIComponent(v.join("="));
  }
  return null;
}

function authed(req: Request, st: MockStore) {
  const auth = req.headers.get("authorization");
  if (auth === `Bearer ${MOCK_API_KEY}`) return true;
  const s = cookieValue(req, COOKIE);
  return !!s && st.sessions.has(s);
}

// ---- domain-list parsing for preview/upload ----
const DOMAIN_RE = /^(?=.{1,253}$)(?:[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$/i;

async function readText(file: File): Promise<string> {
  if (file.name.endsWith(".gz")) {
    const ds = file.stream().pipeThrough(new DecompressionStream("gzip"));
    return await new Response(ds).text();
  }
  return await file.text();
}
function splitCSV(line: string) {
  return line.split(",").map((c) => c.trim().replace(/^"|"$/g, ""));
}
function detect(text: string, name: string) {
  const lines = text.split(/\r?\n/).filter((l) => l.trim() !== "");
  const csv = /\.csv(\.gz)?$/i.test(name) || (lines[0]?.includes(",") ?? false);
  if (!csv) return { format: "txt", columns: ["domain"], rows: lines.map((l) => [l.trim()]), header: false };
  const first = splitCSV(lines[0] ?? "");
  const header = !first.some((c) => DOMAIN_RE.test(c));
  const columns = header ? first : first.map((_, i) => `column_${i + 1}`);
  return { format: "csv", columns, rows: (header ? lines.slice(1) : lines).map(splitCSV), header };
}
function suggest(columns: string[], rows: string[][]) {
  const named = columns.findIndex((c) => /^(domain|host|hostname|site|url|name)$/i.test(c));
  if (named >= 0) return columns[named];
  let best = -1, bestScore = 0;
  columns.forEach((_, i) => {
    const score = rows.slice(0, 50).filter((r) => DOMAIN_RE.test(r[i] ?? "")).length;
    if (score > bestScore) [best, bestScore] = [i, score];
  });
  return best >= 0 ? columns[best] : null;
}

// ---- router ----
type Ctx = { req: Request; url: URL; st: MockStore; parts: string[] };
type H = (c: Ctx) => Promise<Response> | Response;
const routes: [string, string, H][] = [];
const route = (method: string, pattern: string, h: H) => routes.push([method, pattern, h]);

function match(pattern: string, path: string): string[] | null {
  const p = pattern.split("/").filter(Boolean);
  const a = path.split("/").filter(Boolean);
  if (p.length !== a.length) return null;
  const params: string[] = [];
  for (let i = 0; i < p.length; i++) {
    if (p[i] === ":") params.push(decodeURIComponent(a[i]));
    else if (p[i] !== a[i]) return null;
  }
  return params;
}

const PUBLIC = new Set(["/health", "/auth/login"]);

// Mirrors the controller's CSRF guard (docs/api.md): writes with a body must be JSON or multipart,
// and requests the browser marks cross-site are refused.
function csrfRejected(req: Request) {
  if (!["POST", "PUT", "DELETE"].includes(req.method)) return false;
  if (req.headers.get("sec-fetch-site") === "cross-site") return true;
  const len = req.headers.get("content-length");
  const hasBody = req.body !== null && len !== "0";
  if (!hasBody) return false;
  const ct = (req.headers.get("content-type") ?? "").toLowerCase();
  return !(ct.startsWith("application/json") || ct.startsWith("multipart/form-data"));
}

// Mirrors the login limit: 5 failed logins per minute per username -> 429 + Retry-After.
const LOGIN_LIMIT = 5;
function loginBlocked(st: MockStore, username: string): number {
  const now = st.now();
  const fails = (st.loginFails.get(username) ?? []).filter((t) => now - t < 60_000);
  st.loginFails.set(username, fails);
  return fails.length >= LOGIN_LIMIT ? Math.ceil((fails[0] + 60_000 - now) / 1000) : 0;
}

export async function handle(req: Request, st: MockStore = getStore()): Promise<Response> {
  const url = new URL(req.url);
  const path = url.pathname.replace(/^\/api\/v1/, "") || "/";
  let methodMatched = false;
  for (const [method, pattern, h] of routes) {
    const parts = match(pattern, path);
    if (!parts) continue;
    methodMatched = true;
    if (method !== req.method) continue;
    try {
      if (csrfRejected(req)) throw new HttpError(403, "forbidden", "writes must be application/json or multipart/form-data");
      if (!PUBLIC.has(path) && !authed(req, st)) throw new HttpError(401, "unauthorized", "login required");
      st.tick();
      return await h({ req, url, st, parts });
    } catch (e) {
      if (e instanceof RateLimited)
        return json({ error: { code: "rate_limited", message: e.message } }, 429, undefined, { "Retry-After": String(e.seconds) });
      if (e instanceof HttpError) return json({ error: { code: e.code, message: e.message } }, e.status);
      return json({ error: { code: "internal", message: e instanceof Error ? e.message : String(e) } }, 500);
    }
  }
  if (methodMatched) return json({ error: { code: "bad_request", message: `method ${req.method} not allowed` } }, 405);
  return json({ error: { code: "not_found", message: `no route ${req.method} ${path}` } }, 404);
}

// Health & auth
route("GET", "/health", () => json({ status: "ok", version: "0.1.0-mock", db: "ok", s3: "ok" }, 200, S.Health));
route("POST", "/auth/login", async ({ req, st }) => {
  const b = await body(req);
  const username = str(b.username);
  const wait = loginBlocked(st, username);
  if (wait > 0) throw new RateLimited(wait);
  if (username !== USER || str(b.password) !== PASS) {
    st.loginFails.get(username)!.push(st.now());
    throw new HttpError(401, "unauthorized", "wrong username or password");
  }
  const sid = `mock-${hex(st.rng, 32)}`;
  st.sessions.add(sid);
  return json({ user: { username: USER } }, 200, S.Me, {
    "Set-Cookie": `${COOKIE}=${sid}; Path=/; HttpOnly; SameSite=Lax`,
  });
});
route("POST", "/auth/logout", ({ req, st }) => {
  const s = cookieValue(req, COOKIE);
  if (s) st.sessions.delete(s);
  return noContent({ "Set-Cookie": `${COOKIE}=; Path=/; HttpOnly; SameSite=Lax; Max-Age=0` });
});
route("GET", "/auth/me", () => json({ user: { username: USER } }, 200, S.Me));

// Dashboard
route("GET", "/stats", ({ st }) => json(st.stats(), 200, S.Stats));

// Datasets
route("GET", "/datasets", ({ st, url }) => {
  const status = url.searchParams.get("status");
  const q = url.searchParams.get("q")?.toLowerCase();
  const items = st.datasets
    .filter((d) => !status || d.status === status)
    .filter((d) => !q || d.name.toLowerCase().includes(q) || d.id.toLowerCase().includes(q))
    .sort((a, b) => b.created_at.localeCompare(a.created_at));
  return json(paginate(items, url), 200, S.page(S.Dataset));
});
route("GET", "/datasets/s3", ({ st, url }) => json(paginate(st.s3, url), 200, S.page(S.S3Object)));
route("POST", "/datasets/preview", async ({ req }) => {
  const file = (await req.formData()).get("file");
  if (!(file instanceof File)) throw bad("multipart field 'file' is required");
  const d = detect(await readText(file), file.name);
  return json(
    { format: d.format, columns: d.columns, rows: d.rows.slice(0, 10), suggested_column: suggest(d.columns, d.rows) },
    200, S.DatasetPreview,
  );
});
route("POST", "/datasets/upload", async ({ req, st }) => {
  const fd = await req.formData();
  const file = fd.get("file");
  const name = str(fd.get("name"));
  if (!(file instanceof File)) throw bad("multipart field 'file' is required");
  if (!name) throw bad("name is required");
  if (!/\.(txt|csv)(\.gz)?$/i.test(file.name)) throw bad(`unsupported format: ${file.name} (use .txt, .csv or .gz)`);
  const d = detect(await readText(file), file.name);
  const column = str(fd.get("column")) || (d.format === "csv" ? suggest(d.columns, d.rows) : "domain");
  const idx = d.columns.indexOf(column ?? "");
  if (d.format === "csv" && idx < 0) throw bad(`column '${column}' not found; columns: ${d.columns.join(", ")}`);
  const values = d.rows.map((r) => (r[Math.max(0, idx)] ?? "").toLowerCase().replace(/^https?:\/\//, "").replace(/\/.*$/, "").replace(/\.$/, ""));
  const valid = values.filter((v) => DOMAIN_RE.test(v));
  const unique = new Set(valid);
  const sha = hex(st.rng, 64);
  const ds: S.Dataset = {
    id: st.id("ds"), name, source: "upload", status: "importing", domains: unique.size,
    duplicates_removed: valid.length - unique.size, invalid_rows: values.length - valid.length,
    bytes: file.size, sha256: sha, s3_key: `internet-map/datasets/${sha}/${name}.txt.gz`,
    provenance: d.format === "csv" ? { filename: file.name, column } : { filename: file.name },
    error: null, created_at: iso(st.now()), ready_at: null,
  };
  st.datasets.unshift(ds);
  st.since.set(ds.id, st.now());
  st.log({ action: "dataset.upload", target: ds.id, details: { name, filename: file.name } });
  return json(ds, 202, S.Dataset);
});
route("POST", "/datasets/import-s3", async ({ req, st }) => {
  const b = await body(req);
  const key = str(b.key);
  const obj = st.s3.find((o) => o.key === key);
  if (!obj) throw notFound(`s3 object ${key}`);
  if (obj.imported_dataset_id) throw conflict("conflict", `already imported as ${obj.imported_dataset_id}`);
  const name = str(b.name) || obj.name.replace(/\.(txt|csv)(\.gz)?$/, "");
  const ds: S.Dataset = {
    id: st.id("ds"), name, source: "s3", status: "importing", domains: Math.round(obj.bytes / 13.2),
    duplicates_removed: 0, invalid_rows: 0, bytes: obj.bytes, sha256: hex(st.rng, 64), s3_key: obj.key,
    provenance: { s3_key: obj.key }, error: null, created_at: iso(st.now()), ready_at: null,
  };
  obj.imported_dataset_id = ds.id;
  st.datasets.unshift(ds);
  st.since.set(ds.id, st.now());
  st.log({ action: "dataset.import_s3", target: ds.id, details: { key } });
  return json(ds, 202, S.Dataset);
});
route("POST", "/datasets/import-url", async ({ req, st }) => {
  const b = await body(req);
  const u = str(b.url);
  const name = str(b.name);
  if (!/^https:\/\/\S+$/.test(u)) throw bad("url must be an https:// URL");
  if (!name) throw bad("name is required");
  const sha = hex(st.rng, 64);
  const ds: S.Dataset = {
    id: st.id("ds"), name, source: "feed", status: "importing", domains: 250_000 + Math.floor(st.rng() * 750_000),
    duplicates_removed: 0, invalid_rows: 0, bytes: 0, sha256: sha, s3_key: `internet-map/datasets/${sha}/${name}.txt.gz`,
    provenance: { url: u }, error: null, created_at: iso(st.now()), ready_at: null,
  };
  ds.bytes = Math.round(ds.domains * 13.2);
  st.datasets.unshift(ds);
  st.since.set(ds.id, st.now());
  st.log({ action: "dataset.import_url", target: ds.id, details: { url: u } });
  return json(ds, 202, S.Dataset);
});
const findDataset = (st: MockStore, id: string) => {
  const d = st.datasets.find((x) => x.id === id);
  if (!d) throw notFound(`dataset ${id}`);
  return d;
};
route("GET", "/datasets/:", ({ st, parts }) => json(findDataset(st, parts[0]), 200, S.Dataset));
route("GET", "/datasets/:/sample", ({ st, parts, url }) => {
  const d = findDataset(st, parts[0]);
  const limit = Math.min(200, Number(url.searchParams.get("limit") ?? 20) || 20);
  const domains = d.status === "ready" ? st.wordpress.slice(0, 400).filter((_, i) => i % 7 === d.id.length % 7).slice(0, limit).map((w) => w.host) : [];
  return json({ domains }, 200, S.DatasetSample);
});
route("DELETE", "/datasets/:", ({ st, parts }) => {
  const d = findDataset(st, parts[0]);
  const user = st.campaigns.find((c) => c.dataset_ids.includes(d.id) && ["running", "queued", "paused", "stopping"].includes(c.status));
  if (user) throw conflict("conflict", `dataset is used by campaign "${user.name}" (${user.status})`);
  st.datasets = st.datasets.filter((x) => x.id !== d.id);
  for (const o of st.s3) if (o.imported_dataset_id === d.id) o.imported_dataset_id = null;
  st.log({ action: "dataset.delete", target: d.id, details: { name: d.name } });
  return noContent();
});

// Campaigns
const findCampaign = (st: MockStore, id: string) => {
  const c = st.campaigns.find((x) => x.id === id);
  if (!c) throw notFound(`campaign ${id}`);
  return c;
};
route("GET", "/campaigns", ({ st, url }) => {
  const status = url.searchParams.get("status");
  const items = st.campaigns.filter((c) => !status || c.status === status).sort((a, b) => b.created_at.localeCompare(a.created_at));
  return json(paginate(items, url), 200, S.page(S.Campaign));
});
route("POST", "/campaigns", async ({ req, st }) => {
  const b = await body(req);
  const name = str(b.name);
  const ids = Array.isArray(b.dataset_ids) ? b.dataset_ids.map(String) : [];
  const opts = (b.options ?? {}) as Record<string, unknown>;
  if (!name) throw bad("name is required");
  if (ids.length === 0) throw bad("pick at least one dataset");
  const ds = ids.map((id) => findDataset(st, id));
  const notReady = ds.find((d) => d.status !== "ready");
  if (notReady) throw conflict("conflict", `dataset "${notReady.name}" is ${notReady.status}`);
  const total = ds.reduce((s, d) => s + d.domains, 0);
  const c: S.Campaign = {
    id: st.id("cp"), name, status: "queued", dataset_ids: ids,
    options: { components: opts.components !== false, only_new: opts.only_new === true },
    total, done: 0, pending: total, leased: 0, outcomes: {}, wordpress: { verified: 0, probable: 0 },
    hosts_per_second: 0, eta_seconds: null, created_at: iso(st.now()), started_at: null, finished_at: null,
  };
  st.campaigns.unshift(c);
  st.since.set(c.id, st.now());
  st.log({ action: "campaign.create", target: c.id, details: { name, dataset_ids: ids } });
  return json(c, 201, S.Campaign);
});
route("GET", "/campaigns/:", ({ st, parts }) => json(findCampaign(st, parts[0]), 200, S.Campaign));
const transitions: Record<string, { from: S.CampaignStatus[]; to: S.CampaignStatus }> = {
  pause: { from: ["running", "queued"], to: "paused" },
  resume: { from: ["paused"], to: "running" },
  stop: { from: ["running", "paused", "queued"], to: "stopping" },
};
for (const action of Object.keys(transitions)) {
  route("POST", `/campaigns/:/${action}`, ({ st, parts }) => {
    const c = findCampaign(st, parts[0]);
    const tr = transitions[action];
    if (!tr.from.includes(c.status)) throw conflict("conflict", `cannot ${action} a ${c.status} campaign`);
    c.status = tr.to;
    if (tr.to === "paused") {
      c.pending += c.leased;
      c.leased = 0;
      c.hosts_per_second = 0;
      c.eta_seconds = null;
    }
    if (tr.to === "running" && !c.started_at) c.started_at = iso(st.now());
    if (tr.to === "stopping") st.since.set(c.id, st.now());
    st.log({ action: `campaign.${action}`, target: c.id });
    return json(c, 200, S.Campaign);
  });
}
route("GET", "/campaigns/:/timeseries", ({ st, parts, url }) => {
  const minutes = Math.min(24 * 60, Math.max(1, Number(url.searchParams.get("minutes") ?? 60) || 60));
  return json(st.timeseries(findCampaign(st, parts[0]), minutes), 200, S.TimeSeries);
});

// Results & WordPress
route("GET", "/results", ({ st, url }) => {
  const cid = url.searchParams.get("campaign_id");
  const outcome = url.searchParams.get("outcome");
  const q = url.searchParams.get("q")?.toLowerCase();
  const items = st.results.filter(
    (r) => (!cid || r.campaign_id === cid) && (!outcome || r.outcome === outcome) && (!q || r.host.includes(q)),
  );
  return json(paginate(items, url), 200, S.page(S.ScanResult));
});
function wpFilter(st: MockStore, url: URL) {
  const verdict = url.searchParams.get("verdict");
  const version = url.searchParams.get("version");
  const component = url.searchParams.get("component")?.toLowerCase();
  const q = url.searchParams.get("q")?.toLowerCase();
  return st.wordpress
    .filter(
      (w) =>
        (!verdict || w.verdict === verdict) &&
        (!version || (w.version ?? "").startsWith(version)) &&
        (!component || w.components.some((c) => c.toLowerCase() === component || c.toLowerCase().endsWith(`:${component}`))) &&
        (!q || w.host.includes(q)),
    )
    .sort((a, b) => b.last_seen.localeCompare(a.last_seen));
}
route("GET", "/wordpress", ({ st, url }) => json(paginate(wpFilter(st, url), url), 200, S.page(S.WordPressRow)));
route("GET", "/wordpress/summary", ({ st }) => {
  const byVersion = new Map<string, number>();
  const comps = new Map<string, number>();
  for (const w of st.wordpress) {
    const v = w.version ? w.version.split(".").slice(0, 2).join(".") : "unknown";
    byVersion.set(v, (byVersion.get(v) ?? 0) + 1);
    for (const c of w.components) comps.set(c, (comps.get(c) ?? 0) + 1);
  }
  return json(
    {
      total: st.wordpress.length,
      by_version: [...byVersion].map(([version, count]) => ({ version, count })).sort((a, b) => b.count - a.count),
      top_components: [...comps].map(([name, count]) => ({ name, count })).sort((a, b) => b.count - a.count).slice(0, 15),
    },
    200, S.WordPressSummary,
  );
});
route("GET", "/wordpress/export.csv", ({ st, url }) => {
  const esc = (v: string) => (/[",\n]/.test(v) ? `"${v.replace(/"/g, '""')}"` : v);
  const lines = ["host,verdict,version,components,ip,server,first_seen,last_seen"];
  for (const w of wpFilter(st, url)) {
    lines.push([w.host, w.verdict, w.version ?? "", w.components.join(" "), w.ip ?? "", w.server ?? "", w.first_seen, w.last_seen].map(esc).join(","));
  }
  return new Response(lines.join("\n") + "\n", {
    headers: { "Content-Type": "text/csv; charset=utf-8", "Content-Disposition": 'attachment; filename="wordpress.csv"' },
  });
});

// Exports
route("GET", "/exports", ({ st, url }) =>
  json(paginate([...st.exports].sort((a, b) => b.created_at.localeCompare(a.created_at)), url), 200, S.page(S.Export)),
);
route("POST", "/exports", async ({ req, st }) => {
  const b = await body(req);
  if (str(b.kind) !== "wordpress-all-time") throw bad("kind must be wordpress-all-time");
  if (st.exports.some((e) => e.status === "running")) throw conflict("conflict", "an export is already running");
  const e: S.Export = {
    id: st.id("ex"), kind: "wordpress-all-time", status: "running", domains: null, bytes: null, sha256: null,
    s3_key: null, error: null, created_at: iso(st.now()), finished_at: null,
  };
  st.exports.unshift(e);
  st.since.set(e.id, st.now());
  st.log({ action: "export.create", target: e.id });
  return json(e, 202, S.Export);
});
route("GET", "/exports/:", ({ st, parts }) => {
  const e = st.exports.find((x) => x.id === parts[0]);
  if (!e) throw notFound(`export ${parts[0]}`);
  return json(e, 200, S.Export);
});

// Agents
route("GET", "/agents", ({ st, url }) => json(paginate(st.agents, url), 200, S.page(S.Agent)));
route("POST", "/agents", async ({ req, st }) => {
  const name = str((await body(req)).name);
  if (!/^[a-z0-9][a-z0-9-]{1,62}$/i.test(name)) throw bad("name must be 2–63 letters, digits or dashes");
  if (st.agents.some((a) => a.name === name)) throw conflict("conflict", `agent ${name} already exists`);
  const agent: S.Agent = {
    id: st.id("ag"), name, droplet_id: null, ip: "", version: "", online: false, last_heartbeat: null,
    hosts_per_second: 0, concurrency: { dns: 1024, http: 256 }, cpu_percent: 0, mem_percent: 0,
    net_mbps: { rx: 0, tx: 0 }, leased: 0,
  };
  st.agents.push(agent);
  st.log({ action: "agent.create", target: agent.id, details: { name } });
  return json({ agent, token: `ema_${hex(st.rng, 40)}` }, 201, S.CreatedAgent);
});
route("DELETE", "/agents/:", ({ st, parts }) => {
  const a = st.agents.find((x) => x.id === parts[0]);
  if (!a) throw notFound(`agent ${parts[0]}`);
  st.agents = st.agents.filter((x) => x.id !== a.id);
  st.log({ action: "agent.revoke", target: a.id, details: { name: a.name } });
  return noContent();
});

// Fleet
const requireFleet = (st: MockStore) => {
  if (!st.fleetConfigured) throw conflict("not_configured", "DigitalOcean token is not set");
};
route("GET", "/fleet", ({ st }) => json(st.fleet(), 200, S.Fleet));
route("GET", "/fleet/options", ({ st }) => json({ regions: st.regions, sizes: st.sizes }, 200, S.FleetOptions));
function checkCapacity(st: MockStore, adding: number, size: string) {
  const sz = st.sizes.find((s) => s.slug === size);
  if (!sz) throw bad(`unknown size ${size}`);
  if (st.droplets.length + adding > st.dropletLimit)
    throw conflict("droplet_limit", `account droplet limit is ${st.dropletLimit}; you have ${st.droplets.length}`);
  const projected = st.projectedWith(adding * sz.price_hourly_usd);
  if (projected > st.fleetSettings.budget_monthly_usd)
    throw conflict(
      "budget_exceeded",
      `projected month cost $${projected.toFixed(0)} would exceed the $${st.fleetSettings.budget_monthly_usd} budget`,
    );
}
route("POST", "/fleet/droplets", async ({ req, st }) => {
  requireFleet(st);
  const b = await body(req);
  const count = Number(b.count);
  const region = str(b.region) || st.fleetSettings.default_region;
  const size = str(b.size) || st.fleetSettings.default_size;
  if (!Number.isInteger(count) || count < 1 || count > 20) throw bad("count must be 1–20");
  const reg = st.regions.find((r) => r.slug === region);
  if (!reg || !reg.available) throw bad(`region ${region} is not available`);
  checkCapacity(st, count, size);
  const created = Array.from({ length: count }, () => {
    const d = st.newDroplet(region, size);
    st.droplets.push(d);
    return d;
  });
  st.log({ action: "fleet.create", target: null, details: { count, region, size } });
  return json({ droplets: created }, 202, S.CreatedDroplets);
});
const findDroplet = (st: MockStore, id: string) => {
  const d = st.droplets.find((x) => String(x.id) === id);
  if (!d) throw notFound(`droplet ${id}`);
  return d;
};
route("DELETE", "/fleet/droplets/:", ({ st, parts }) => {
  requireFleet(st);
  const d = findDroplet(st, parts[0]);
  st.droplets = st.droplets.filter((x) => x.id !== d.id);
  st.agents = st.agents.filter((a) => a.droplet_id !== d.id);
  st.log({ action: "fleet.delete", target: String(d.id), details: { name: d.name } });
  return new Response(null, { status: 202 });
});
route("POST", "/fleet/droplets/:/actions", async ({ req, st, parts }) => {
  requireFleet(st);
  const d = findDroplet(st, parts[0]);
  const type = str((await body(req)).type);
  if (!["reboot", "replace", "upgrade_agent"].includes(type)) throw bad("type must be reboot, replace or upgrade_agent");
  const ag = st.agents.find((a) => a.droplet_id === d.id);
  if (ag && type === "upgrade_agent") ag.version = "0.1.1";
  st.log({ action: `fleet.${type}`, target: String(d.id), details: { name: d.name } });
  return new Response(null, { status: 202 });
});
route("POST", "/fleet/scale", async ({ req, st }) => {
  requireFleet(st);
  const count = Number((await body(req)).count);
  if (!Number.isInteger(count) || count < 0 || count > st.dropletLimit) throw bad(`count must be 0–${st.dropletLimit}`);
  const n = st.droplets.length;
  const creating = Math.max(0, count - n);
  const deleting = Math.max(0, n - count);
  if (creating) checkCapacity(st, creating, st.fleetSettings.default_size);
  for (let i = 0; i < creating; i++) st.droplets.push(st.newDroplet(st.fleetSettings.default_region, st.fleetSettings.default_size));
  if (deleting) {
    const gone = st.droplets.slice(-deleting).map((d) => d.id);
    st.droplets = st.droplets.filter((d) => !gone.includes(d.id));
    st.agents = st.agents.filter((a) => a.droplet_id === null || !gone.includes(a.droplet_id));
  }
  st.log({ action: "fleet.scale", target: null, details: { from: n, to: count } });
  return json({ creating, deleting }, 202, S.ScaleResult);
});
route("PUT", "/fleet/settings", async ({ req, st }) => {
  const b = await body(req);
  const next = { ...st.fleetSettings, ...b };
  const parsed = S.FleetSettings.safeParse(next);
  if (!parsed.success) throw bad(parsed.error.issues.map((i) => `${i.path.join(".")}: ${i.message}`).join("; "));
  if (parsed.data.min > parsed.data.max) throw bad("min must be ≤ max");
  if (parsed.data.budget_monthly_usd < 0) throw bad("budget must be ≥ 0");
  st.fleetSettings = parsed.data;
  st.log({ action: "fleet.settings", target: null, details: b });
  return json(st.fleetSettings, 200, S.FleetSettings);
});
route("PUT", "/fleet/token", async ({ req, st }) => {
  const token = str((await body(req)).token);
  if (!/^dop_v1_[a-f0-9]{16,}$/.test(token)) throw bad("token should look like dop_v1_<hex>");
  st.fleetConfigured = true;
  st.log({ action: "fleet.token", target: null });
  return noContent();
});

// Settings, opt-out, audit
route("GET", "/settings", ({ st }) => json(st.settings, 200, S.ScannerSettings));
route("PUT", "/settings", async ({ req, st }) => {
  const parsed = S.ScannerSettings.safeParse({ ...st.settings, ...(await body(req)) });
  if (!parsed.success) throw bad(parsed.error.issues.map((i) => `${i.path.join(".")}: ${i.message}`).join("; "));
  const s = parsed.data;
  if (s.per_ip_limit < 1 || s.per_ip_limit > 64) throw bad("per_ip_limit must be 1–64");
  if (s.timeout_ms < 500 || s.timeout_ms > 60_000) throw bad("timeout_ms must be 500–60000");
  if (s.max_body_kb < 1 || s.max_body_kb > 4096) throw bad("max_body_kb must be 1–4096");
  if (!/^\S+@\S+\.\S+$/.test(s.abuse_email)) throw bad("abuse_email must be an email address");
  st.settings = s;
  st.log({ action: "settings.update", target: null });
  return json(s, 200, S.ScannerSettings);
});
route("GET", "/optout", ({ st, url }) => {
  const q = url.searchParams.get("q")?.toLowerCase();
  return json(paginate(st.optout.filter((o) => !q || o.pattern.includes(q)), url), 200, S.page(S.OptOut));
});
route("POST", "/optout", async ({ req, st }) => {
  const b = await body(req);
  const pattern = str(b.pattern).toLowerCase();
  if (!/^(\*\.)?([a-z0-9-]+\.)+[a-z]{2,63}$/.test(pattern)) throw bad("pattern must be a domain or *.domain");
  if (st.optout.some((o) => o.pattern === pattern)) throw conflict("conflict", `${pattern} is already opted out`);
  const o: S.OptOut = { id: st.id("oo"), pattern, reason: str(b.reason) || null, created_at: iso(st.now()) };
  st.optout.unshift(o);
  st.log({ action: "optout.create", target: pattern });
  return json(o, 201, S.OptOut);
});
route("DELETE", "/optout/:", ({ st, parts }) => {
  const o = st.optout.find((x) => x.id === parts[0]);
  if (!o) throw notFound(`opt-out ${parts[0]}`);
  st.optout = st.optout.filter((x) => x.id !== o.id);
  st.log({ action: "optout.delete", target: o.pattern });
  return noContent();
});
route("GET", "/audit", ({ st, url }) => json(paginate(st.audit, url), 200, S.page(S.AuditEntry)));
