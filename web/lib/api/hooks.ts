"use client";
// TanStack Query hooks over endpoints.ts. Live views poll (docs/api.md: 2–5 s, no websockets).
import {
  keepPreviousData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
  type QueryKey,
} from "@tanstack/react-query";
import * as E from "./endpoints";
import type { Page } from "./schemas";

export const POLL_FAST = 2000;
export const POLL = 3000;
export const POLL_SLOW = 5000;

export const keys = {
  health: ["health"] as const,
  me: ["me"] as const,
  stats: ["stats"] as const,
  datasets: (q?: object) => ["datasets", q ?? {}] as const,
  dataset: (id: string) => ["dataset", id] as const,
  datasetSample: (id: string) => ["dataset", id, "sample"] as const,
  s3: ["datasets-s3"] as const,
  campaigns: (q?: object) => ["campaigns", q ?? {}] as const,
  campaign: (id: string) => ["campaign", id] as const,
  timeseries: (id: string, m: number) => ["campaign", id, "timeseries", m] as const,
  results: (q: object) => ["results", q] as const,
  wordpress: (q: object) => ["wordpress", q] as const,
  wpSummary: ["wordpress-summary"] as const,
  exports: ["exports"] as const,
  agents: ["agents"] as const,
  fleet: ["fleet"] as const,
  fleetOptions: ["fleet-options"] as const,
  settings: ["settings"] as const,
  optout: (q?: string) => ["optout", q ?? ""] as const,
  audit: ["audit"] as const,
};

export const useHealth = () => useQuery({ queryKey: keys.health, queryFn: E.getHealth, refetchInterval: POLL_SLOW });
export const useMe = () => useQuery({ queryKey: keys.me, queryFn: E.getMe, retry: false, staleTime: 60_000 });
export const useStats = () => useQuery({ queryKey: keys.stats, queryFn: E.getStats, refetchInterval: POLL_FAST });

/** Cursor-paginated list: "load more" appends the next page. */
export function usePaged<T>(key: QueryKey, fetchPage: (cursor: string | null) => Promise<Page<T>>, refetchInterval?: number) {
  const q = useInfiniteQuery({
    queryKey: key,
    queryFn: ({ pageParam }) => fetchPage(pageParam),
    initialPageParam: null as string | null,
    getNextPageParam: (last) => last.next_cursor,
    placeholderData: keepPreviousData,
    refetchInterval,
  });
  const items = q.data?.pages.flatMap((p) => p.items) ?? [];
  return { ...q, items };
}

export const useDatasets = (q: { status?: string; q?: string }) =>
  usePaged(keys.datasets(q), (cursor) => E.listDatasets({ ...q, cursor }), POLL_SLOW);
export const useDataset = (id: string) =>
  useQuery({
    queryKey: keys.dataset(id),
    queryFn: () => E.getDataset(id),
    refetchInterval: (query) => (query.state.data?.status === "importing" ? POLL_FAST : false),
  });
export const useDatasetSample = (id: string, enabled: boolean) =>
  useQuery({ queryKey: keys.datasetSample(id), queryFn: () => E.getDatasetSample(id, 20), enabled });
export const useS3Objects = (enabled: boolean) =>
  usePaged([...keys.s3, enabled], (cursor) => (enabled ? E.listS3Datasets(cursor) : Promise.resolve({ items: [], next_cursor: null })));

export const useCampaigns = (q: { status?: string }) =>
  usePaged(keys.campaigns(q), (cursor) => E.listCampaigns({ ...q, cursor }), POLL);
export const useCampaign = (id: string) =>
  useQuery({ queryKey: keys.campaign(id), queryFn: () => E.getCampaign(id), refetchInterval: POLL_FAST });
export const useTimeseries = (id: string, minutes: number) =>
  useQuery({ queryKey: keys.timeseries(id, minutes), queryFn: () => E.getCampaignTimeseries(id, minutes), refetchInterval: POLL_SLOW });

export const useResults = (q: E.ResultFilters) => usePaged(keys.results(q), (cursor) => E.listResults({ ...q, cursor }));
export const useWordPress = (q: E.WordPressFilters) => usePaged(keys.wordpress(q), (cursor) => E.listWordPress({ ...q, cursor }));
export const useWordPressSummary = () => useQuery({ queryKey: keys.wpSummary, queryFn: E.getWordPressSummary });

export const useExports = () =>
  usePaged(keys.exports, (cursor) => E.listExports(cursor), POLL);
export const useAgents = () => useQuery({ queryKey: keys.agents, queryFn: E.listAgents, refetchInterval: POLL });
export const useFleet = () => useQuery({ queryKey: keys.fleet, queryFn: E.getFleet, refetchInterval: POLL });
export const useFleetOptions = () => useQuery({ queryKey: keys.fleetOptions, queryFn: E.getFleetOptions, staleTime: 5 * 60_000 });
export const useSettings = () => useQuery({ queryKey: keys.settings, queryFn: E.getSettings });
export const useOptOut = (q?: string) => usePaged(keys.optout(q), (cursor) => E.listOptOut(q, cursor));
export const useAudit = () => usePaged(keys.audit, (cursor) => E.listAudit(cursor), POLL_SLOW);

/** Mutation that invalidates the given query-key prefixes on success. */
export function useAction<V, R>(fn: (v: V) => Promise<R>, invalidate: QueryKey[], onSuccess?: (r: R, v: V) => void) {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: fn,
    onSuccess: async (r, v) => {
      await Promise.all(invalidate.map((k) => qc.invalidateQueries({ queryKey: k })));
      onSuccess?.(r, v);
    },
  });
}
