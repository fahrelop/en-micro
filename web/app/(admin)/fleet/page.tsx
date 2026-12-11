"use client";
import { useEffect, useState } from "react";
import { keys, useAction, useFleet, useFleetOptions } from "@/lib/api/hooks";
import { createDroplets, deleteDroplet, dropletAction, scaleFleet, setFleetToken, updateFleetSettings } from "@/lib/api/endpoints";
import type { Droplet, Fleet, FleetSettings } from "@/lib/api/schemas";
import {
  Badge, Button, Card, Checkbox, ConfirmDialog, Dialog, ErrorNote, Field, Input, PageHeader, Progress, Select, Stat, useToast,
} from "@/components/ui";
import { DataTable, Mono, OnlineBadge, StatusBadge } from "@/components/domain";
import { ago, dateTime, rate, usd } from "@/lib/format";

const FLEET_KEYS = [keys.fleet, keys.agents, keys.stats];

export default function FleetPage() {
  const { data: f, error, isLoading } = useFleet();
  if (isLoading) return <p className="text-sm text-slate-500">Loading…</p>;
  if (error || !f)
    return (
      <>
        <PageHeader title="Fleet" />
        <ErrorNote error={error ?? "Fleet unavailable"} />
      </>
    );
  if (!f.configured)
    return (
      <>
        <PageHeader title="Fleet" subtitle="DigitalOcean droplets that run scan agents." />
        <Card title="Connect DigitalOcean" className="max-w-xl">
          <p className="mb-4 text-sm text-slate-600">
            Add a DigitalOcean API token with read and write scope. It is stored on the controller and never shown again.
          </p>
          <TokenForm />
        </Card>
      </>
    );
  return <FleetView f={f} />;
}

function FleetView({ f }: { f: Fleet }) {
  const toast = useToast();
  const [creating, setCreating] = useState(false);
  const [scaling, setScaling] = useState(false);
  const [deleting, setDeleting] = useState<Droplet | null>(null);
  const [action, setAction] = useState<{ d: Droplet; type: "reboot" | "replace" | "upgrade_agent" } | null>(null);

  const del = useAction((id: number) => deleteDroplet(id), FLEET_KEYS, () => {
    toast(`Deleting ${deleting?.name}`);
    setDeleting(null);
  });
  const act = useAction(({ id, type }: { id: number; type: "reboot" | "replace" | "upgrade_agent" }) => dropletAction(id, type), FLEET_KEYS, (_, v) => {
    toast(`${ACTION_LABEL[v.type]} requested`);
    setAction(null);
  });

  const over = f.cost.projected_month_usd > f.cost.budget_monthly_usd;
  const online = f.droplets.filter((d) => d.agent?.online).length;
  const stuck = f.droplets.filter((d) => d.agent_stuck);

  return (
    <>
      <PageHeader
        title="Fleet"
        subtitle={
          <span className="flex flex-wrap items-center gap-2">
            DigitalOcean account <Badge tone={f.account?.status === "active" ? "green" : "amber"}>{f.account?.status ?? "unknown"}</Badge>
            {f.account && !f.account.email_verified && <Badge tone="amber">email not verified</Badge>}
            <span className="text-slate-400">·</span> {f.droplets.length} / {f.account?.droplet_limit ?? "?"} droplets
          </span>
        }
        actions={
          <>
            <Button onClick={() => setScaling(true)}>Scale to…</Button>
            <Button variant="primary" onClick={() => setCreating(true)}>
              Create droplets
            </Button>
          </>
        }
      />

      {f.error && <ErrorNote error={`DigitalOcean: ${f.error}`} className="mb-4" />}
      {f.autoscale.last_error && (
        <div role="alert" className="mb-4 rounded-md border border-amber-200 bg-amber-50 px-3 py-2 text-sm text-amber-900">
          <strong>Autoscale is failing:</strong> {f.autoscale.last_error}
          <span className="text-amber-800">
            {f.autoscale.last_error_at && ` (since ${ago(f.autoscale.last_error_at)})`}
            {f.autoscale.next_attempt_at && `. Next attempt ${dateTime(f.autoscale.next_attempt_at)}.`}
          </span>
        </div>
      )}
      {stuck.length > 0 && (
        <div role="alert" className="mb-4 rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-800">
          <strong>
            {stuck.length} droplet{stuck.length === 1 ? "" : "s"} without a working agent
          </strong>{" "}
          (older than 10 minutes and the agent is not online, so cloud-init failed or the agent died). Replace{" "}
          {stuck.length === 1 ? "it" : "them"} from the table below.
        </div>
      )}

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat label="Cost / hour" value={usd(f.cost.hourly_usd)} sub={`${f.droplets.length} droplets · ${online} agents online`} />
        <Stat label="Month to date" value={usd(f.cost.month_to_date_usd)} />
        <Stat
          label="Projected month"
          value={usd(f.cost.projected_month_usd, 0)}
          tone={over ? "bad" : "default"}
          sub={
            <span>
              budget {usd(f.cost.budget_monthly_usd, 0)}
              {over && <span className="ml-1 font-medium text-red-700">· over budget</span>}
            </span>
          }
        />
        <div className="rounded-lg border border-slate-200 bg-white px-4 py-3 shadow-sm">
          <div className="text-xs font-medium uppercase tracking-wide text-slate-500">Bandwidth pool</div>
          <div className="mt-1 text-2xl font-semibold tabular-nums">
            {f.bandwidth.used_tb.toFixed(1)} <span className="text-base font-normal text-slate-500">/ {f.bandwidth.pool_tb} TB</span>
          </div>
          <Progress value={f.bandwidth.used_tb} max={f.bandwidth.pool_tb} className="mt-2" tone={f.bandwidth.projected_tb > f.bandwidth.pool_tb ? "amber" : "indigo"} />
          <div className="mt-1 text-xs text-slate-500">projected {f.bandwidth.projected_tb} TB this month</div>
        </div>
      </div>

      <Card pad={false} className="mt-6" title="Droplets">
        <DataTable
          rows={f.droplets}
          rowKey={(d) => String(d.id)}
          rowClassName={(d) => (d.agent_stuck ? "bg-red-50/60" : undefined)}
          empty="No droplets. Create some to start scanning."
          columns={[
            {
              header: "Droplet",
              cell: (d) => (
                <div>
                  <div className="whitespace-nowrap font-medium text-slate-900" title={d.name}>
                    {d.name.split(".")[0]}
                  </div>
                  <Mono className="text-slate-400">
                    #{d.id} · {d.ip || "IP pending"}
                  </Mono>
                </div>
              ),
            },
            { header: "Status", cell: (d) => <StatusBadge status={d.status} /> },
            { header: "Region / size", cell: (d) => <span className="text-slate-600">{d.region} · {d.size}</span> },
            {
              header: "Agent",
              cell: (d) =>
                d.agent_stuck ? (
                  <Badge tone="red" dot>
                    stuck
                  </Badge>
                ) : d.agent ? (
                  <OnlineBadge online={d.agent.online} />
                ) : (
                  <span className="text-xs text-slate-400">waiting</span>
                ),
            },
            { header: "Hosts/s", align: "right", cell: (d) => (d.agent?.online ? rate(d.agent.hosts_per_second) : "—") },
            { header: "CPU", align: "right", cell: (d) => (d.agent?.online ? `${Math.round(d.agent.cpu_percent)}%` : "—") },
            { header: "Net rx", align: "right", cell: (d) => (d.agent?.online ? `${rate(d.agent.net_mbps.rx, 0)} Mbps` : "—") },
            { header: "$/h", align: "right", cell: (d) => usd(d.price_hourly_usd) },
            { header: "Age", cell: (d) => <span className="whitespace-nowrap text-slate-500">{ago(d.created_at)}</span> },
            {
              header: "",
              align: "right",
              cell: (d) => (
                <div className="flex justify-end gap-1">
                  {d.agent_stuck && (
                    <Button size="sm" variant="danger" onClick={() => setAction({ d, type: "replace" })}>
                      Replace
                    </Button>
                  )}
                  <Select
                    aria-label={`Actions for ${d.name}`}
                    small
                    className="w-28"
                    value=""
                    disabled={d.status !== "active"}
                    onChange={(e) => e.target.value && setAction({ d, type: e.target.value as "reboot" | "replace" | "upgrade_agent" })}
                  >
                    <option value="">Actions…</option>
                    <option value="reboot">Reboot</option>
                    <option value="upgrade_agent">Upgrade agent</option>
                    <option value="replace">Replace</option>
                  </Select>
                  <Button size="sm" variant="danger" onClick={() => setDeleting(d)}>
                    Delete
                  </Button>
                </div>
              ),
            },
          ]}
        />
      </Card>

      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <SettingsForm settings={f.settings} />
        <Card title="DigitalOcean token">
          <p className="mb-4 text-sm text-slate-600">The token is write-only. Paste a new one to rotate it.</p>
          <TokenForm rotate />
        </Card>
      </div>

      <CreateDropletsDialog open={creating} onClose={() => setCreating(false)} f={f} />
      <ScaleDialog open={scaling} onClose={() => setScaling(false)} f={f} />
      <ConfirmDialog
        open={!!deleting}
        onClose={() => {
          setDeleting(null);
          del.reset();
        }}
        onConfirm={() => deleting && del.mutate(deleting.id)}
        title="Delete droplet?"
        confirmLabel="Delete droplet"
        danger
        busy={del.isPending}
        error={del.error}
      >
        <p>
          <strong>{deleting?.name}</strong> will be destroyed in DigitalOcean, and its agent goes offline. This can’t be undone.
        </p>
      </ConfirmDialog>
      <ConfirmDialog
        open={!!action}
        onClose={() => {
          setAction(null);
          act.reset();
        }}
        onConfirm={() => action && act.mutate({ id: action.d.id, type: action.type })}
        title={action ? `${ACTION_LABEL[action.type]}?` : ""}
        confirmLabel={action ? ACTION_LABEL[action.type] : ""}
        danger={action?.type === "replace"}
        busy={act.isPending}
        error={act.error}
      >
        <p>
          {action?.type === "reboot" && "The droplet is rebooted; its agent is offline until it comes back."}
          {action?.type === "upgrade_agent" && "The agent on this droplet is upgraded."}
          {action?.type === "replace" && "The droplet is destroyed and recreated."}{" "}
          <strong>{action?.d.name}</strong>
        </p>
      </ConfirmDialog>
    </>
  );
}

const ACTION_LABEL = { reboot: "Reboot", replace: "Replace", upgrade_agent: "Upgrade agent" } as const;

function CreateDropletsDialog({ open, onClose, f }: { open: boolean; onClose: () => void; f: Fleet }) {
  const toast = useToast();
  const opts = useFleetOptions();
  const [count, setCount] = useState(1);
  const [region, setRegion] = useState(f.settings.default_region);
  const [size, setSize] = useState(f.settings.default_size);
  const create = useAction(() => createDroplets({ count, region, size }), FLEET_KEYS, (r) => {
    toast(`Creating ${r.droplets.length} droplet${r.droplets.length === 1 ? "" : "s"}`);
    close();
  });
  const close = () => {
    create.reset();
    onClose();
  };
  const sz = opts.data?.sizes.find((s) => s.slug === size);
  const sizes = opts.data?.sizes.filter((s) => s.regions.includes(region)) ?? [];
  const extraMonthly = (sz?.price_monthly_usd ?? 0) * count;

  return (
    <Dialog
      open={open}
      onClose={close}
      title="Create droplets"
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button variant="primary" busy={create.isPending} disabled={!sz || count < 1} onClick={() => create.mutate(undefined)}>
            Create {count} droplet{count === 1 ? "" : "s"}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <ErrorNote error={opts.error} />
        <div className="grid grid-cols-3 gap-3">
          <Field label="Count">{(id) => <Input id={id} type="number" min={1} max={20} value={count} onChange={(e) => setCount(Math.max(1, Number(e.target.value) || 1))} />}</Field>
          <Field label="Region">
            {(id) => (
              <Select id={id} value={region} onChange={(e) => setRegion(e.target.value)}>
                {opts.data?.regions.map((r) => (
                  <option key={r.slug} value={r.slug} disabled={!r.available}>
                    {r.name}
                    {r.available ? "" : " (unavailable)"}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Field label="Size">
            {(id) => (
              <Select id={id} value={size} onChange={(e) => setSize(e.target.value)}>
                {sizes.map((s) => (
                  <option key={s.slug} value={s.slug}>
                    {s.slug} · {s.vcpus} vCPU · {s.memory_mb / 1024} GB
                  </option>
                ))}
              </Select>
            )}
          </Field>
        </div>
        {sz && (
          <div className="rounded-md bg-slate-50 px-3 py-2 text-sm text-slate-700">
            {usd(sz.price_hourly_usd * count)}/hour · about {usd(extraMonthly, 0)}/month at full month · +{sz.transfer_tb * count} TB transfer.
            <div className="mt-1 text-xs text-slate-500">
              Current projection {usd(f.cost.projected_month_usd, 0)} of {usd(f.cost.budget_monthly_usd, 0)} budget. The controller refuses creations that would exceed it.
            </div>
          </div>
        )}
        <ErrorNote error={create.error} />
      </div>
    </Dialog>
  );
}

function ScaleDialog({ open, onClose, f }: { open: boolean; onClose: () => void; f: Fleet }) {
  const toast = useToast();
  const [count, setCount] = useState(f.droplets.length);
  useEffect(() => {
    if (open) setCount(f.droplets.length);
    // only reset when the dialog opens
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [open]);
  const scale = useAction(() => scaleFleet(count), FLEET_KEYS, (r) => {
    toast(r.creating || r.deleting ? `Scaling: +${r.creating} / −${r.deleting}` : "Already at that size");
    close();
  });
  const close = () => {
    scale.reset();
    onClose();
  };
  const diff = count - f.droplets.length;
  return (
    <Dialog
      open={open}
      onClose={close}
      title="Scale fleet"
      footer={
        <>
          <Button onClick={close}>Cancel</Button>
          <Button variant={diff < 0 ? "danger" : "primary"} busy={scale.isPending} disabled={diff === 0} onClick={() => scale.mutate(undefined)}>
            Scale to {count}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="Target droplet count" hint={`Now ${f.droplets.length}. New droplets use ${f.settings.default_region} / ${f.settings.default_size}.`}>
          {(id) => (
            <Input id={id} type="number" min={0} max={f.account?.droplet_limit ?? 25} value={count} onChange={(e) => setCount(Math.max(0, Number(e.target.value) || 0))} className="w-32" />
          )}
        </Field>
        {diff !== 0 && (
          <p className="text-sm text-slate-700">
            {diff > 0 ? `Creates ${diff} droplet${diff === 1 ? "" : "s"}.` : `Deletes ${-diff} droplet${diff === -1 ? "" : "s"} and their agents.`}
          </p>
        )}
        <ErrorNote error={scale.error} />
      </div>
    </Dialog>
  );
}

function SettingsForm({ settings }: { settings: FleetSettings }) {
  const toast = useToast();
  const opts = useFleetOptions();
  const [s, setS] = useState(settings);
  const [dirty, setDirty] = useState(false);
  useEffect(() => {
    if (!dirty) setS(settings);
  }, [settings, dirty]);
  const set = <K extends keyof FleetSettings>(k: K, v: FleetSettings[K]) => {
    setS((x) => ({ ...x, [k]: v }));
    setDirty(true);
  };
  const save = useAction(() => updateFleetSettings(s), [keys.fleet], () => {
    toast("Fleet settings saved");
    setDirty(false);
  });
  return (
    <Card title="Fleet settings">
      <form
        className="space-y-4"
        onSubmit={(e) => {
          e.preventDefault();
          save.mutate(undefined);
        }}
      >
        <Checkbox label="Autoscale" hint="Let the controller keep the droplet count between min and max." checked={s.autoscale} onChange={(v) => set("autoscale", v)} />
        <div className="grid grid-cols-3 gap-3">
          <Field label="Min">{(id) => <Input id={id} type="number" min={0} value={s.min} onChange={(e) => set("min", Number(e.target.value))} disabled={!s.autoscale} />}</Field>
          <Field label="Max">{(id) => <Input id={id} type="number" min={0} value={s.max} onChange={(e) => set("max", Number(e.target.value))} disabled={!s.autoscale} />}</Field>
          <Field label="Budget $/month">{(id) => <Input id={id} type="number" min={0} value={s.budget_monthly_usd} onChange={(e) => set("budget_monthly_usd", Number(e.target.value))} />}</Field>
        </div>
        <div className="grid grid-cols-2 gap-3">
          <Field label="Default region">
            {(id) => (
              <Select id={id} value={s.default_region} onChange={(e) => set("default_region", e.target.value)}>
                {opts.data?.regions.filter((r) => r.available).map((r) => (
                  <option key={r.slug} value={r.slug}>
                    {r.name}
                  </option>
                )) ?? <option value={s.default_region}>{s.default_region}</option>}
              </Select>
            )}
          </Field>
          <Field label="Default size">
            {(id) => (
              <Select id={id} value={s.default_size} onChange={(e) => set("default_size", e.target.value)}>
                {opts.data?.sizes.map((z) => (
                  <option key={z.slug} value={z.slug}>
                    {z.slug} · {usd(z.price_monthly_usd, 0)}/mo
                  </option>
                )) ?? <option value={s.default_size}>{s.default_size}</option>}
              </Select>
            )}
          </Field>
        </div>
        <Field label="Hostname domain" hint="Droplets are named em-agent-<region>-<n>.<domain>.">
          {(id) => <Input id={id} value={s.hostname_domain} onChange={(e) => set("hostname_domain", e.target.value)} />}
        </Field>
        <ErrorNote error={save.error} />
        <div className="flex justify-end gap-2">
          {dirty && (
            <Button
              type="button"
              variant="ghost"
              onClick={() => {
                setS(settings);
                setDirty(false);
                save.reset();
              }}
            >
              Discard
            </Button>
          )}
          <Button type="submit" variant="primary" disabled={!dirty} busy={save.isPending}>
            Save settings
          </Button>
        </div>
      </form>
    </Card>
  );
}

function TokenForm({ rotate }: { rotate?: boolean }) {
  const toast = useToast();
  const [token, setToken] = useState("");
  const save = useAction(() => setFleetToken(token), [keys.fleet], () => {
    toast(rotate ? "Token rotated" : "DigitalOcean connected");
    setToken("");
  });
  return (
    <form
      className="flex flex-wrap items-start gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        save.mutate(undefined);
      }}
    >
      <Input
        aria-label="DigitalOcean API token"
        type="password"
        autoComplete="off"
        placeholder="dop_v1_…"
        value={token}
        onChange={(e) => setToken(e.target.value)}
        className="min-w-0 flex-1 font-mono"
      />
      <Button type="submit" variant={rotate ? "secondary" : "primary"} disabled={!token} busy={save.isPending}>
        {rotate ? "Rotate token" : "Save token"}
      </Button>
      <ErrorNote error={save.error} className="w-full" />
    </form>
  );
}
