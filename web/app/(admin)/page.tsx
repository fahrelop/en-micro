"use client";
import Link from "next/link";
import { useCampaigns, useStats } from "@/lib/api/hooks";
import { Card, ErrorNote, PageHeader, Progress, Stat } from "@/components/ui";
import { BarBreakdown } from "@/components/charts";
import { StatusBadge } from "@/components/domain";
import { compact, duration, humanize, num, pct, rate, usd } from "@/lib/format";

export default function DashboardPage() {
  const { data: s, error } = useStats();
  const running = useCampaigns({ status: "running" });

  const outcomes = s
    ? Object.entries(s.outcomes_last_hour)
        .map(([k, v]) => ({ label: humanize(k), value: v }))
        .sort((a, b) => b.value - a.value)
    : [];
  const outcomesTotal = outcomes.reduce((x, o) => x + o.value, 0);

  return (
    <>
      <PageHeader title="Dashboard" subtitle="Live scan throughput, results and fleet cost. Refreshes every 2 s." />
      <ErrorNote error={error} className="mb-4" />

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat label="Hosts / second" value={s ? rate(s.hosts_per_second) : "—"} sub={s ? `${s.campaigns.running} running · ${s.campaigns.paused} paused` : undefined} />
        <Stat label="Scanned total" value={s ? compact(s.scanned_total) : "—"} sub={s ? `${compact(s.http_responses_total)} HTTP responses (${pct(s.http_responses_total, s.scanned_total)})` : undefined} />
        <Stat label="WordPress verified" value={s ? compact(s.wordpress.verified) : "—"} sub={s ? `+ ${compact(s.wordpress.probable)} probable` : undefined} />
        <Stat
          label="Agents online"
          value={s ? `${s.agents.online} / ${s.agents.total}` : "—"}
          tone={s && s.agents.online < s.agents.total ? "warn" : "default"}
          sub={s ? `${s.fleet.droplets} droplets` : undefined}
        />
        <Stat label="Queue pending" value={s ? compact(s.queue.pending) : "—"} sub={s ? `${compact(s.queue.leased)} leased to agents` : undefined} />
        <Stat label="Fleet cost / hour" value={s ? usd(s.fleet.hourly_cost_usd) : "—"} sub={s ? `${usd(s.fleet.month_to_date_usd)} month to date` : undefined} />
      </div>

      <div className="mt-6 grid gap-6 lg:grid-cols-5">
        <Card title="Outcomes, last hour" className="lg:col-span-3">
          <BarBreakdown data={outcomes} format={compact} total={outcomesTotal} emptyText="No scans in the last hour" />
        </Card>
        <Card
          title="Running campaigns"
          className="lg:col-span-2"
          actions={
            <Link href="/campaigns" className="text-xs font-medium text-indigo-600 hover:underline">
              All campaigns
            </Link>
          }
        >
          {running.items.length === 0 ? (
            <p className="py-6 text-center text-sm text-slate-500">
              {running.isLoading ? "Loading…" : "Nothing running."}{" "}
              {!running.isLoading && (
                <Link href="/campaigns" className="text-indigo-600 hover:underline">
                  Start a campaign
                </Link>
              )}
            </p>
          ) : (
            <ul className="space-y-4">
              {running.items.map((c) => (
                <li key={c.id}>
                  <div className="mb-1 flex items-center justify-between gap-2 text-sm">
                    <Link href={`/campaigns/${c.id}`} className="truncate font-medium text-slate-900 hover:text-indigo-700">
                      {c.name}
                    </Link>
                    <StatusBadge status={c.status} />
                  </div>
                  <Progress value={c.done} max={c.total} />
                  <div className="mt-1 flex justify-between text-xs text-slate-500">
                    <span>
                      {num(c.done)} / {num(c.total)} ({pct(c.done, c.total)})
                    </span>
                    <span>ETA {duration(c.eta_seconds)}</span>
                  </div>
                </li>
              ))}
            </ul>
          )}
        </Card>
      </div>
    </>
  );
}
