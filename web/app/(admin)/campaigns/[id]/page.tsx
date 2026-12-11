"use client";
import Link from "next/link";
import { useParams } from "next/navigation";
import { useState } from "react";
import { useAction, useCampaign, useDatasets, useTimeseries } from "@/lib/api/hooks";
import { campaignAction } from "@/lib/api/endpoints";
import { Badge, Button, Card, ConfirmDialog, ErrorNote, KV, PageHeader, Progress, Select, Stat, useToast } from "@/components/ui";
import { BarBreakdown, TimeSeriesChart } from "@/components/charts";
import { Mono, StatusBadge, campaignActions } from "@/components/domain";
import { compact, dateTime, duration, humanize, num, pct, rate } from "@/lib/format";

export default function CampaignPage() {
  const { id } = useParams<{ id: string }>();
  const toast = useToast();
  const { data: c, error, isLoading } = useCampaign(id);
  const [minutes, setMinutes] = useState(60);
  const ts = useTimeseries(id, minutes);
  const datasets = useDatasets({});
  const [confirmStop, setConfirmStop] = useState(false);
  const act = useAction((a: "pause" | "resume" | "stop") => campaignAction(id, a), [["campaign", id], ["campaigns"], ["stats"]], (r, a) => {
    toast(`${a === "stop" ? "Stopping" : a === "pause" ? "Paused" : "Resumed"} “${r.name}”`);
    setConfirmStop(false);
  });

  if (isLoading) return <p className="text-sm text-slate-500">Loading…</p>;
  if (error || !c)
    return (
      <>
        <PageHeader title="Campaign" />
        <ErrorNote error={error ?? "Not found"} />
      </>
    );

  const can = campaignActions(c.status);
  const outcomes = Object.entries(c.outcomes)
    .map(([k, v]) => ({ label: humanize(k), value: v }))
    .sort((a, b) => b.value - a.value);
  const http = c.outcomes.http_response ?? 0;

  return (
    <>
      <div className="mb-2 text-sm">
        <Link href="/campaigns" className="text-slate-500 hover:text-slate-800">
          ← Campaigns
        </Link>
      </div>
      <PageHeader
        title={c.name}
        subtitle={
          <span className="flex items-center gap-2">
            <StatusBadge status={c.status} /> <Mono className="text-slate-400">{c.id}</Mono>
          </span>
        }
        actions={
          <>
            {can.resume && (
              <Button variant="primary" busy={act.isPending && act.variables === "resume"} onClick={() => act.mutate("resume")}>
                Resume
              </Button>
            )}
            {can.pause && (
              <Button busy={act.isPending && act.variables === "pause"} onClick={() => act.mutate("pause")}>
                Pause
              </Button>
            )}
            {can.stop && (
              <Button variant="danger" onClick={() => setConfirmStop(true)}>
                Stop
              </Button>
            )}
          </>
        }
      />
      {act.error && !confirmStop && <ErrorNote error={act.error} className="mb-4" />}

      <Card className="mb-6">
        <div className="mb-2 flex flex-wrap items-baseline justify-between gap-2">
          <span className="text-2xl font-semibold tabular-nums">{pct(c.done, c.total)}</span>
          <span className="text-sm text-slate-500">
            {num(c.done)} of {num(c.total)} hosts · {num(c.pending)} pending · {num(c.leased)} leased
          </span>
        </div>
        <Progress value={c.done} max={c.total} tone={c.status === "completed" ? "green" : c.status === "failed" ? "red" : "indigo"} className="h-3" />
      </Card>

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat label="Hosts / second" value={c.status === "running" ? rate(c.hosts_per_second) : "—"} />
        <Stat label="ETA" value={duration(c.eta_seconds)} />
        <Stat label="WordPress verified" value={compact(c.wordpress.verified)} sub={`${pct(c.wordpress.verified, http)} of HTTP responses`} />
        <Stat label="WordPress probable" value={compact(c.wordpress.probable)} />
      </div>

      <Card
        title="Throughput"
        className="mt-6"
        actions={
          <Select aria-label="Time window" value={minutes} onChange={(e) => setMinutes(Number(e.target.value))} className="h-7 w-32 text-xs">
            <option value={60}>Last hour</option>
            <option value={360}>Last 6 hours</option>
            <option value={1440}>Last 24 hours</option>
          </Select>
        }
      >
        <ErrorNote error={ts.error} />
        <div className="grid gap-6 lg:grid-cols-2">
          <TimeSeriesChart points={ts.data?.points ?? []} dataKey="hosts_per_second" label="Hosts per second" unit="hosts/s" />
          <TimeSeriesChart points={ts.data?.points ?? []} dataKey="wordpress_per_minute" label="WordPress sites found per minute" unit="sites/min" />
        </div>
      </Card>

      <div className="mt-6 grid gap-6 lg:grid-cols-5">
        <Card title="Outcomes" className="lg:col-span-3">
          <BarBreakdown data={outcomes} format={num} total={c.done} emptyText="No hosts scanned yet" />
        </Card>
        <Card title="Details" className="lg:col-span-2">
          <KV
            rows={[
              [
                "Datasets",
                <span key="ds" className="flex flex-col">
                  {c.dataset_ids.map((d) => (
                    <Link key={d} href={`/datasets/${d}`} className="text-indigo-600 hover:underline">
                      {datasets.items.find((x) => x.id === d)?.name ?? d}
                    </Link>
                  ))}
                </span>,
              ],
              [
                "Options",
                <span key="opt" className="flex gap-2">
                  <Badge tone={c.options.components ? "indigo" : "gray"}>{c.options.components ? "components" : "no components"}</Badge>
                  {c.options.only_new && <Badge tone="indigo">only new</Badge>}
                </span>,
              ],
              ["Created", dateTime(c.created_at)],
              ["Started", dateTime(c.started_at)],
              ["Finished", dateTime(c.finished_at)],
              [
                "Results",
                <Link key="res" href={`/results?campaign_id=${c.id}`} className="text-indigo-600 hover:underline">
                  Browse results →
                </Link>,
              ],
            ]}
          />
        </Card>
      </div>

      <ConfirmDialog
        open={confirmStop}
        onClose={() => {
          setConfirmStop(false);
          act.reset();
        }}
        onConfirm={() => act.mutate("stop")}
        title="Stop campaign?"
        confirmLabel="Stop campaign"
        danger
        busy={act.isPending}
        error={act.error}
      >
        <p>
          The campaign moves to <strong>stopping</strong> and then <strong>stopped</strong>; a stopped campaign can’t be resumed. To scan the{" "}
          {num(c.total - c.done)} remaining hosts later, start a new campaign with “only new hosts”.
        </p>
      </ConfirmDialog>
    </>
  );
}
