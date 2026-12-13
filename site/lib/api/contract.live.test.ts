// Live contract test: every public endpoint of a REAL controller, through the
// site's proxy, validated against the zod schemas the pages use.
//   EM_LIVE_URL=http://127.0.0.1:3001 npx vitest run lib/api/contract.live.test.ts
import { describe, expect, it } from "vitest";
import * as S from "./schemas";
import type { z } from "zod";

const base = process.env.EM_LIVE_URL?.replace(/\/+$/, "");
const live = base ? describe : describe.skip;

async function call<T>(path: string, schema: z.ZodType<T>, init: RequestInit = {}, status = 200): Promise<{ data: T; res: Response }> {
  const res = await fetch(`${base}/api/lens/v1${path}`, init);
  expect(res.status, `${path}: ${res.status}`).toBe(status);
  const data = schema.parse(await res.json());
  return { data, res };
}

live("lens API contract", () => {
  it("providers", async () => {
    const { data } = await call("/auth/providers", S.Providers);
    for (const p of data.providers) expect(["google", "github"]).toContain(p);
  });

  it("overview, fields", async () => {
    const { data: o } = await call("/overview", S.Overview);
    expect(o.overview.assets).toBeGreaterThan(0);
    const { data: f } = await call("/fields", S.Fields);
    expect(f.fields.map((x) => x.name)).toContain("app");
    expect(f.techs.map((x) => x.slug)).toContain("wordpress");
  });

  it("search, stats, host", async () => {
    const q = encodeURIComponent('app="wordpress"');
    const { data } = await call(`/search?q=${q}`, S.SearchResult);
    expect(data.items.length).toBeGreaterThan(0);
    await call(`/stats?q=${q}`, S.Stats);
    await call(`/host/${encodeURIComponent(data.items[0].host)}`, S.HostBody);
    // A plain-HTTP or header-less site must parse too (nullable fields).
    await call(`/search?q=${encodeURIComponent('status_code="200"')}`, S.SearchResult);
  });

  it("errors carry code, message and pos", async () => {
    const res = await fetch(`${base}/api/lens/v1/search?q=${encodeURIComponent('app="x" &&')}`);
    expect(res.status).toBe(400);
    const e = S.ApiErrorBody.parse(await res.json());
    expect(e.error.code).toBe("bad_query");
    expect(e.error.pos).toBe(10);
  });

  it("signup, me, api key, search with the key", async () => {
    const email = `contract-${Date.now()}@example.org`;
    const json = { "Content-Type": "application/json" };
    const { res } = await call("/auth/signup", S.UserBody, { method: "POST", headers: json, body: JSON.stringify({ email, password: "contract-password-1" }) }, 201);
    const cookie = res.headers.get("set-cookie")!.split(";")[0];
    const { data: me } = await call("/auth/me", S.Me, { headers: { cookie } });
    expect(me.user?.email).toBe(email);
    expect(me.login_methods).toEqual(["password"]);
    const { data: k } = await call("/auth/apikey", S.NewKey, { method: "POST", headers: { ...json, cookie }, body: "{}" }, 201);
    const { data: r } = await call(`/search?size=5&q=${encodeURIComponent('app="wordpress"')}`, S.SearchResult, { headers: { authorization: `Bearer ${k.api_key}` } });
    expect(r.plan.plan).toBe("free");
    expect(r.usage?.results).toBe(r.items.length);
    const { data: me2 } = await call("/auth/me", S.Me, { headers: { cookie } });
    expect(me2.api_key?.prefix).toBe(k.api_key.slice(0, me2.api_key!.prefix.length));
  });
});
