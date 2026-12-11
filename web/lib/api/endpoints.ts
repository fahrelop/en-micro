// One function per row of docs/api.md.
import { api, apiURL, type Query } from "./client";
import * as S from "./schemas";

// Health & auth
export const getHealth = () => api("/health", { schema: S.Health });
export const login = (username: string, password: string) =>
  api("/auth/login", { method: "POST", body: { username, password }, schema: S.Me });
export const logout = () => api<void>("/auth/logout", { method: "POST" });
export const getMe = () => api("/auth/me", { schema: S.Me });

// Dashboard
export const getStats = () => api("/stats", { schema: S.Stats });

// Datasets
export const listDatasets = (q: { status?: string; q?: string; cursor?: string | null; limit?: number } = {}) =>
  api("/datasets", { query: q, schema: S.page(S.Dataset) });
export const getDataset = (id: string) => api(`/datasets/${id}`, { schema: S.Dataset });
export const previewDataset = (file: File) => {
  const fd = new FormData();
  fd.set("file", file);
  return api("/datasets/preview", { method: "POST", body: fd, schema: S.DatasetPreview });
};
export const uploadDataset = (file: File, name: string, column?: string | null) => {
  const fd = new FormData();
  fd.set("file", file);
  fd.set("name", name);
  if (column) fd.set("column", column);
  return api("/datasets/upload", { method: "POST", body: fd, schema: S.Dataset });
};
export const listS3Datasets = (cursor?: string | null) =>
  api("/datasets/s3", { query: { cursor }, schema: S.page(S.S3Object) });
export const importS3Dataset = (key: string, name?: string) =>
  api("/datasets/import-s3", { method: "POST", body: { key, name: name || undefined }, schema: S.Dataset });
export const importURLDataset = (url: string, name: string) =>
  api("/datasets/import-url", { method: "POST", body: { url, name }, schema: S.Dataset });
export const getDatasetSample = (id: string, limit = 20) =>
  api(`/datasets/${id}/sample`, { query: { limit }, schema: S.DatasetSample });
export const deleteDataset = (id: string) => api<void>(`/datasets/${id}`, { method: "DELETE" });

// Campaigns
export const listCampaigns = (q: { status?: string; cursor?: string | null; limit?: number } = {}) =>
  api("/campaigns", { query: q, schema: S.page(S.Campaign) });
export const createCampaign = (body: { name: string; dataset_ids: string[]; options: S.CampaignOptions }) =>
  api("/campaigns", { method: "POST", body, schema: S.Campaign });
export const getCampaign = (id: string) => api(`/campaigns/${id}`, { schema: S.Campaign });
export const campaignAction = (id: string, action: "pause" | "resume" | "stop") =>
  api(`/campaigns/${id}/${action}`, { method: "POST", schema: S.Campaign });
export const getCampaignTimeseries = (id: string, minutes = 60) =>
  api(`/campaigns/${id}/timeseries`, { query: { minutes }, schema: S.TimeSeries });

// Results & WordPress
export type ResultFilters = { campaign_id?: string; outcome?: string; q?: string };
export const listResults = (q: ResultFilters & { cursor?: string | null; limit?: number }) =>
  api("/results", { query: q, schema: S.page(S.ScanResult) });
export type WordPressFilters = { verdict?: string; version?: string; component?: string; q?: string };
export const listWordPress = (q: WordPressFilters & { cursor?: string | null; limit?: number }) =>
  api("/wordpress", { query: q, schema: S.page(S.WordPressRow) });
export const getWordPressSummary = () => api("/wordpress/summary", { schema: S.WordPressSummary });
export const wordPressExportURL = (q: WordPressFilters) => apiURL("/wordpress/export.csv", q as Query);

// Exports
export const listExports = (cursor?: string | null) => api("/exports", { query: { cursor }, schema: S.page(S.Export) });
export const createExport = (kind = "wordpress-all-time") =>
  api("/exports", { method: "POST", body: { kind }, schema: S.Export });
export const getExport = (id: string) => api(`/exports/${id}`, { schema: S.Export });

// Agents
export const listAgents = () => api("/agents", { schema: S.page(S.Agent) });
export const createAgent = (name: string) => api("/agents", { method: "POST", body: { name }, schema: S.CreatedAgent });
export const deleteAgent = (id: string) => api<void>(`/agents/${id}`, { method: "DELETE" });

// Fleet
export const getFleet = () => api("/fleet", { schema: S.Fleet });
export const getFleetOptions = () => api("/fleet/options", { schema: S.FleetOptions });
export const createDroplets = (body: { count: number; region: string; size: string }) =>
  api("/fleet/droplets", { method: "POST", body, schema: S.CreatedDroplets });
export const deleteDroplet = (id: number) => api<void>(`/fleet/droplets/${id}`, { method: "DELETE" });
export const dropletAction = (id: number, type: "reboot" | "replace" | "upgrade_agent") =>
  api<void>(`/fleet/droplets/${id}/actions`, { method: "POST", body: { type } });
export const scaleFleet = (count: number) =>
  api("/fleet/scale", { method: "POST", body: { count }, schema: S.ScaleResult });
export const updateFleetSettings = (patch: Partial<S.FleetSettings>) =>
  api("/fleet/settings", { method: "PUT", body: patch, schema: S.FleetSettings });
export const setFleetToken = (token: string) => api<void>("/fleet/token", { method: "PUT", body: { token } });

// Settings, opt-out, audit
export const getSettings = () => api("/settings", { schema: S.ScannerSettings });
export const updateSettings = (body: S.ScannerSettings) =>
  api("/settings", { method: "PUT", body, schema: S.ScannerSettings });
export const listOptOut = (q?: string, cursor?: string | null) =>
  api("/optout", { query: { q, cursor }, schema: S.page(S.OptOut) });
export const addOptOut = (pattern: string, reason: string) =>
  api("/optout", { method: "POST", body: { pattern, reason }, schema: S.OptOut });
export const deleteOptOut = (id: string) => api<void>(`/optout/${id}`, { method: "DELETE" });
export const listAudit = (cursor?: string | null) => api("/audit", { query: { cursor }, schema: S.page(S.AuditEntry) });
