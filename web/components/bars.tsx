"use client";
// Plain-HTML horizontal bars (no chart library): one series, one validated hue.
import { num } from "@/lib/format";

export const VIZ = {
  series: "#257de0",
  grid: "#e7e7e7",
  axis: "#c2c2c2",
  ink: "#191919",
  ink2: "#666666",
};

/** Horizontal bars, one series, sorted by the caller. Values are direct-labelled; each row has a hover tooltip. */
export function BarBreakdown({
  data,
  format = num,
  total,
  emptyText = "No data yet",
  labelWidth = "w-36",
}: {
  data: { label: string; value: number }[];
  format?: (n: number) => string;
  total?: number;
  emptyText?: string;
  labelWidth?: string;
}) {
  const max = Math.max(0, ...data.map((d) => d.value));
  if (data.length === 0 || max === 0) return <p className="py-6 text-center text-sm text-slate-500">{emptyText}</p>;
  return (
    <ul className="space-y-1.5" role="list">
      {data.map((d) => {
        const share = total ? ` · ${((d.value / total) * 100).toFixed(1)}%` : "";
        return (
          <li key={d.label} className="group flex items-center gap-3 text-sm" title={`${d.label}: ${format(d.value)}${share}`}>
            <span className={`${labelWidth} shrink-0 truncate text-slate-600`}>{d.label}</span>
            <span className="relative h-5 flex-1">
              <span
                className="absolute inset-y-1 left-0 rounded-r-[4px] transition-[width] duration-700 group-hover:opacity-80"
                style={{ width: `${Math.max(0.5, (d.value / max) * 100)}%`, background: VIZ.series }}
              />
            </span>
            <span className="w-24 shrink-0 text-right tabular-nums text-slate-900">
              {format(d.value)}
              {total ? <span className="ml-1 text-xs text-slate-500">{((d.value / total) * 100).toFixed(1)}%</span> : null}
            </span>
          </li>
        );
      })}
    </ul>
  );
}
