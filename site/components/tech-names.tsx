"use client";
import { useCallback } from "react";
import { useFields } from "@/lib/api/hooks";

/** Maps tech slugs to display names (from /fields), falling back to the slug. */
export function useTechNames() {
  const f = useFields();
  return useCallback((slug: string) => f.data?.techs.find((t) => t.slug === slug)?.name ?? slug, [f.data]);
}
