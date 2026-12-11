import { afterEach, describe, expect, it, vi } from "vitest";
import { z } from "zod";
import { api, ApiError, apiURL, buildQuery, setUnauthorizedHandler } from "./client";

const respond = (status: number, body?: unknown) =>
  vi.fn<typeof fetch>(async () =>
    new Response(body === undefined ? null : JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } }),
  );

afterEach(() => setUnauthorizedHandler(null));

describe("buildQuery", () => {
  it("drops empty values and encodes the rest", () => {
    expect(buildQuery({ a: "x y", b: "", c: undefined, d: null, e: 0, f: false })).toBe("?a=x+y&e=0&f=false");
    expect(buildQuery({})).toBe("");
    expect(apiURL("/results", { campaign_id: "cp_1", cursor: null })).toBe("/api/v1/results?campaign_id=cp_1");
  });
});

describe("api", () => {
  it("sends JSON with credentials and parses with the schema", async () => {
    const f = respond(200, { ok: 1 });
    const r = await api("/x", { method: "POST", body: { a: 1 }, schema: z.object({ ok: z.number() }), fetchImpl: f });
    expect(r).toEqual({ ok: 1 });
    const [url, init] = f.mock.calls[0];
    expect(url).toBe("/api/v1/x");
    expect(init?.credentials).toBe("include");
    expect(init?.body).toBe('{"a":1}');
    expect((init?.headers as Record<string, string>)["Content-Type"]).toBe("application/json");
  });

  it("turns the error envelope into ApiError", async () => {
    const f = respond(409, { error: { code: "budget_exceeded", message: "over budget" } });
    const err = await api("/fleet/droplets", { method: "POST", body: {}, fetchImpl: f }).catch((e) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status: 409, code: "budget_exceeded", message: "over budget" });
  });

  it("copes with a non-JSON error body", async () => {
    const f = vi.fn(async () => new Response("<html>bad gateway</html>", { status: 502, statusText: "Bad Gateway" }));
    const err = await api("/stats", { fetchImpl: f }).catch((e) => e);
    expect(err).toMatchObject({ status: 502, code: "internal", message: "502 Bad Gateway" });
  });

  it("calls the unauthorized handler on 401, except for auth routes", async () => {
    const h = vi.fn();
    setUnauthorizedHandler(h);
    await api("/stats", { fetchImpl: respond(401, { error: { code: "unauthorized", message: "login" } }) }).catch(() => {});
    expect(h).toHaveBeenCalledTimes(1);
    await api("/auth/login", { method: "POST", fetchImpl: respond(401, { error: { code: "unauthorized", message: "no" } }) }).catch(() => {});
    expect(h).toHaveBeenCalledTimes(1);
  });

  it("returns undefined for 204", async () => {
    expect(await api("/x", { method: "DELETE", fetchImpl: respond(204) })).toBeUndefined();
  });

  it("rejects responses that break the schema", async () => {
    await expect(api("/x", { schema: z.object({ n: z.number() }), fetchImpl: respond(200, { n: "1" }) })).rejects.toThrow();
  });
});
