// Live contract test: validates real controller responses against the UI's
// zod schemas, so any drift between the Go API and the UI fails here instead
// of breaking a page in production. Skipped unless a controller is given:
//
//   EM_LIVE_URL=https://ctl.example.com EM_LIVE_KEY=$EM_ADMIN_API_KEY npm test -- contract.live
//
// It reads everything and only writes harmless records (an opt-out for a
// reserved .invalid name that it deletes again). Run it before every deploy
// (docs/launch-test.md).
import { describe, expect, it } from "vitest";
import { z } from "zod";
import { api } from "./client";
import * as S from "./schemas";

const BASE = process.env.EM_LIVE_URL?.replace(/\/+$/, "");
const KEY = process.env.EM_LIVE_KEY;

const live: typeof fetch = (input, init) =>
  fetch(`${BASE}${String(input)}`, {
    ...init,
    headers: { ...(init?.headers as Record<string, string>), Authorization: `Bearer ${KEY}` },
  });

const get = <T>(path: string, schema: z.ZodType<T>, query?: Record<string, string>) =>
  api(path, { schema, query, fetchImpl: live });

describe.skipIf(!BASE || !KEY)("live controller contract", () => {
  it("health, me, stats", async () => {
    await get("/health", S.Health);
    await get("/auth/me", S.Me);
    await get("/stats", S.Stats);
  });

  it("datasets", async () => {
    const page = await get("/datasets", S.page(S.Dataset));
    for (const d of page.items.slice(0, 5)) {
      await get(`/datasets/${d.id}`, S.Dataset);
      if (d.status === "ready") await get(`/datasets/${d.id}/sample`, S.DatasetSample, { limit: "5" });
    }
    await get("/datasets/s3", S.page(S.S3Object));
  });

  it("campaigns, timeseries, results", async () => {
    const page = await get("/campaigns", S.page(S.Campaign));
    for (const c of page.items.slice(0, 5)) {
      await get(`/campaigns/${c.id}`, S.Campaign);
      await get(`/campaigns/${c.id}/timeseries`, S.TimeSeries, { minutes: "60" });
    }
    const res = await get("/results", S.page(S.ScanResult), { limit: "200" });
    if (page.items.some((c) => c.done > 0)) expect(res.items.length).toBeGreaterThan(0);
  });

  it("wordpress inventory", async () => {
    await get("/wordpress", S.page(S.WordPressRow), { limit: "200" });
    await get("/wordpress/summary", S.WordPressSummary);
  });

  it("exports, agents", async () => {
    const ex = await get("/exports", S.page(S.Export));
    for (const e of ex.items.slice(0, 3)) await get(`/exports/${e.id}`, S.Export);
    await get("/agents", S.page(S.Agent));
  });

  it("fleet", async () => {
    const fleet = await get("/fleet", S.Fleet);
    if (fleet.configured) await get("/fleet/options", S.FleetOptions);
  });

  it("settings, opt-out, audit", async () => {
    await get("/settings", S.ScannerSettings);
    await get("/optout", S.page(S.OptOut));
    await get("/audit", S.page(S.AuditEntry));
    const o = await api("/optout", {
      method: "POST",
      body: { pattern: "contract-test.invalid", reason: "contract test" },
      schema: S.OptOut,
      fetchImpl: live,
    });
    await api(`/optout/${o.id}`, { method: "DELETE", fetchImpl: live });
  });
});
