"use client";
// Charts follow the dataviz rules: single series -> one validated hue (#257de0),
// thin marks, hairline grid, text in text inks, hover tooltips, no dual axes.
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { useState } from "react";
import { compact, num } from "@/lib/format";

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

const hhmm = (t: string) => new Date(t).toISOString().slice(11, 16);

/** One measure over time. Two measures of different scale get two charts, never a second axis. */
export function TimeSeriesChart({
  points,
  dataKey,
  label,
  unit,
  height = 180,
}: {
  points: { t: string; [k: string]: number | string }[];
  dataKey: string;
  label: string;
  unit: string;
  height?: number;
}) {
  const [showTable, setShowTable] = useState(false);
  return (
    <figure>
      <figcaption className="mb-2 flex items-baseline justify-between">
        <span className="text-sm font-medium text-slate-800">{label}</span>
        <button className="text-xs text-slate-500 underline-offset-2 hover:underline" onClick={() => setShowTable((s) => !s)}>
          {showTable ? "Show chart" : "Show table"}
        </button>
      </figcaption>
      {showTable ? (
        <div className="max-h-48 overflow-y-auto rounded border border-slate-100">
          <table className="w-full text-xs">
            <thead className="sticky top-0 bg-slate-50 text-slate-500">
              <tr>
                <th className="px-3 py-1 text-left font-medium">Time (UTC)</th>
                <th className="px-3 py-1 text-right font-medium">{unit}</th>
              </tr>
            </thead>
            <tbody>
              {[...points].reverse().map((p) => (
                <tr key={p.t} className="border-t border-slate-100">
                  <td className="px-3 py-1 tabular-nums text-slate-600">{hhmm(p.t)}</td>
                  <td className="px-3 py-1 text-right tabular-nums">{num(p[dataKey] as number)}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : (
        <div style={{ height }}>
          <ResponsiveContainer width="100%" height="100%">
            <LineChart data={points} margin={{ top: 6, right: 8, bottom: 0, left: 0 }}>
              <CartesianGrid stroke={VIZ.grid} vertical={false} />
              <XAxis
                dataKey="t"
                tickFormatter={hhmm}
                stroke={VIZ.axis}
                tick={{ fill: VIZ.ink2, fontSize: 11 }}
                tickLine={false}
                minTickGap={40}
              />
              <YAxis
                width={44}
                tickFormatter={(v: number) => compact(v)}
                stroke="transparent"
                tick={{ fill: VIZ.ink2, fontSize: 11 }}
                tickLine={false}
              />
              <Tooltip
                cursor={{ stroke: VIZ.axis, strokeWidth: 1 }}
                contentStyle={{ fontSize: 12, borderRadius: 6, borderColor: "#e2e8f0", color: VIZ.ink }}
                labelFormatter={(t) => `${hhmm(String(t))} UTC`}
                formatter={(v) => [`${num(Number(v))} ${unit}`, label]}
              />
              <Line type="monotone" dataKey={dataKey} stroke={VIZ.series} strokeWidth={2} dot={false} activeDot={{ r: 4, stroke: "#fff", strokeWidth: 2 }} isAnimationActive={false} />
            </LineChart>
          </ResponsiveContainer>
        </div>
      )}
    </figure>
  );
}
