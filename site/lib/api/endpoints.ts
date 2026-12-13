import { api } from "./client";
import * as S from "./schemas";

export const getOverview = () => api("/overview", { schema: S.Overview });
export const getFields = () => api("/fields", { schema: S.Fields });
export const search = (q: string, page: number, size: number) => api("/search", { query: { q, page, size }, schema: S.SearchResult });
export const getStats = (q: string) => api("/stats", { query: { q }, schema: S.Stats });
export const getHost = (host: string) => api(`/host/${encodeURIComponent(host)}`, { schema: S.HostBody });
export const getMe = () => api("/auth/me", { schema: S.Me });
export const signup = (email: string, password: string) => api("/auth/signup", { method: "POST", body: { email, password }, schema: S.UserBody });
export const login = (email: string, password: string) => api("/auth/login", { method: "POST", body: { email, password }, schema: S.UserBody });
export const logout = () => api<void>("/auth/logout", { method: "POST", body: {} });
export const rotateKey = () => api("/auth/apikey", { method: "POST", body: {}, schema: S.NewKey });
export const getProviders = () => api("/auth/providers", { schema: S.Providers });
/** Full-page navigation target that starts a Google or GitHub sign-in. */
export const providerStartURL = (provider: string, next?: string | null) =>
  `/api/lens/v1/auth/${provider}/start${next ? `?next=${encodeURIComponent(next)}` : ""}`;
