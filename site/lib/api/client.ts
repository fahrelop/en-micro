// Typed fetch wrapper for the public lens API. Same-origin: Next.js proxies
// /api/lens/* to the controller.
import type { z } from "zod";
import { ApiErrorBody } from "./schemas";

export const API_BASE = "/api/lens/v1";

export class ApiError extends Error {
  constructor(
    public status: number,
    public code: string,
    message: string,
    public pos?: number,
  ) {
    super(message);
    this.name = "ApiError";
  }
}

export type Query = Record<string, string | number | undefined | null>;

export function buildQuery(q?: Query): string {
  if (!q) return "";
  const p = new URLSearchParams();
  for (const [k, v] of Object.entries(q)) if (v !== undefined && v !== null && v !== "") p.set(k, String(v));
  const s = p.toString();
  return s ? `?${s}` : "";
}

type Options<T> = { method?: "GET" | "POST"; query?: Query; body?: unknown; schema?: z.ZodType<T>; fetchImpl?: typeof fetch };

export async function api<T = unknown>(path: string, opts: Options<T> = {}): Promise<T> {
  const { method = "GET", query, body, schema, fetchImpl = fetch } = opts;
  const init: RequestInit = { method, credentials: "same-origin", headers: {} };
  if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] = "application/json";
  }
  const res = await fetchImpl(`${API_BASE}${path}${buildQuery(query)}`, init);
  if (!res.ok) {
    let code = "internal";
    let message = res.status === 502 || res.status === 504 ? "The search service is unavailable right now." : `${res.status} ${res.statusText}`.trim();
    let pos: number | undefined;
    try {
      const parsed = ApiErrorBody.safeParse(await res.json());
      if (parsed.success) ({ code, message, pos } = parsed.data.error);
    } catch {
      /* non-JSON error body */
    }
    throw new ApiError(res.status, code, message, pos);
  }
  if (res.status === 204) return undefined as T;
  const data: unknown = await res.json();
  return schema ? schema.parse(data) : (data as T);
}

export function errorMessage(err: unknown): string {
  if (err instanceof Error) return err.message;
  return String(err);
}
