// Typed fetch wrapper for the Admin API v1. The base is relative (/api/v1) so the
// browser stays same-origin: Next.js proxies it to the controller when EM_API_URL
// is set, and serves the mock otherwise.
import type { z } from "zod";
import { ApiErrorBody } from "./schemas";

export const API_BASE = "/api/v1";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    /** Seconds from a Retry-After header (429 rate_limited), if any. */
    public retryAfter: number | null = null,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export type Query = Record<string, string | number | boolean | null | undefined>;

export function buildQuery(q?: Query): string {
  if (!q) return "";
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) {
    if (v === undefined || v === null || v === "") continue;
    p.set(k, String(v));
  }
  const s = p.toString();
  return s ? `?${s}` : "";
}

export function apiURL(path: string, query?: Query): string {
  return `${API_BASE}${path}${buildQuery(query)}`;
}

type Options<T> = {
  method?: "GET" | "POST" | "PUT" | "DELETE";
  query?: Query;
  body?: unknown; // JSON-encoded unless FormData
  schema?: z.ZodType<T, z.ZodTypeDef, unknown>;
  fetchImpl?: typeof fetch;
};

let onUnauthorized: (() => void) | null = null;
/** Registers what to do on a 401 (the app redirects to /login). */
export function setUnauthorizedHandler(fn: (() => void) | null) {
  onUnauthorized = fn;
}

export async function api<T = unknown>(path: string, opts: Options<T> = {}): Promise<T> {
  const { method = "GET", query, body, schema, fetchImpl = fetch } = opts;
  const init: RequestInit = { method, credentials: "include", headers: {} };
  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] = "application/json";
  }
  const res = await fetchImpl(apiURL(path, query), init);
  if (!res.ok) {
    let code = "internal";
    let message = `${res.status} ${res.statusText}`.trim();
    try {
      const parsed = ApiErrorBody.safeParse(await res.json());
      if (parsed.success) ({ code, message } = parsed.data.error);
    } catch {
      /* non-JSON error body */
    }
    if (res.status === 401 && !path.startsWith("/auth/") && onUnauthorized) onUnauthorized();
    const ra = Number(res.headers.get("Retry-After"));
    throw new ApiError(res.status, code, message, Number.isFinite(ra) && ra > 0 ? ra : null);
  }
  if (res.status === 204) return undefined as T;
  const data: unknown = await res.json();
  return schema ? schema.parse(data) : (data as T);
}

export function errorMessage(err: unknown): string {
  if (err instanceof ApiError) return err.message;
  if (err instanceof Error) return err.message;
  return String(err);
}
