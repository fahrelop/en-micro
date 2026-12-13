"use client";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import * as E from "./endpoints";

export const keys = {
  overview: ["overview"] as const,
  fields: ["fields"] as const,
  me: ["me"] as const,
  providers: ["providers"] as const,
  search: (q: string, page: number, size: number) => ["search", q, page, size] as const,
  stats: (q: string) => ["stats", q] as const,
  host: (h: string) => ["host", h] as const,
};

export const useOverview = () => useQuery({ queryKey: keys.overview, queryFn: E.getOverview, staleTime: 60_000 });
export const useFields = () => useQuery({ queryKey: keys.fields, queryFn: E.getFields, staleTime: 3_600_000 });
export const useMe = () => useQuery({ queryKey: keys.me, queryFn: E.getMe, staleTime: 30_000 });
export const useSearch = (q: string, page: number, size: number) =>
  useQuery({ queryKey: keys.search(q, page, size), queryFn: () => E.search(q, page, size), enabled: q.trim() !== "", placeholderData: keepPreviousData, staleTime: 60_000 });
export const useStats = (q: string) => useQuery({ queryKey: keys.stats(q), queryFn: () => E.getStats(q), enabled: q.trim() !== "", staleTime: 60_000 });
export const useHost = (h: string) => useQuery({ queryKey: keys.host(h), queryFn: () => E.getHost(h), staleTime: 60_000 });
export const useProviders = () => useQuery({ queryKey: keys.providers, queryFn: E.getProviders, staleTime: 300_000 });
