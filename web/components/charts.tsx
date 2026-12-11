"use client";
// Charts follow the dataviz rules: single series -> one validated hue (#257de0),
// thin marks, hairline grid, text in text inks, hover tooltips, no dual axes.
import { CartesianGrid, Line, LineChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from "recharts";
import { useState } from "react";
import { compact, num } from "@/lib/format";
import { VIZ } from "./bars";

export { BarBreakdown, VIZ } from "./bars";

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
