"use client";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { useAction, useCampaigns, useDatasets } from "@/lib/api/hooks";
import { createCampaign } from "@/lib/api/endpoints";
import { Button, Card, Checkbox, Dialog, ErrorNote, Field, Input, PageHeader, Progress, Select, useToast } from "@/components/ui";
import { DataTable, FilterBar, Mono, StatusBadge } from "@/components/domain";
import { ago, compact, duration, num, pct, rate } from "@/lib/format";

function CampaignsInner() {
  const params = useSearchParams();
  const router = useRouter();
  const [status, setStatus] = useState("");
  const preselect = params.get("new");
  const [creating, setCreating] = useState(!!preselect);
  const list = useCampaigns({ status });

  return (
    <>
      <PageHeader
        title="Campaigns"
        subtitle="Scans of one or more datasets. Progress refreshes every 3 s."
        actions={
          <Button variant="primary" onClick={() => setCreating(true)}>
            New campaign
          </Button>
        }
      />
      <Card pad={false}>
        <FilterBar>
          <Field label="Status">
            {(id) => (
              <Select id={id} value={status} onChange={(e) => setStatus(e.target.value)} className="w-40">
                <option value="">Any</option>
                {["queued", "running", "paused", "stopping", "stopped", "completed", "failed"].map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </Select>
            )}
          </Field>
        </FilterBar>
        <DataTable
          rows={list.items}
          rowKey={(c) => c.id}
          isLoading={list.isLoading}
          error={list.error}
          hasMore={list.hasNextPage}
          onMore={() => list.fetchNextPage()}
          loadingMore={list.isFetchingNextPage}
          onRowClick={(c) => router.push(`/campaigns/${c.id}`)}
          empty={status ? `No ${status} campaigns.` : "No campaigns yet."}
          columns={[
            {
              header: "Name",
              cell: (c) => (
                <div>
                  <Link href={`/campaigns/${c.id}`} className="font-medium text-slate-900 hover:text-indigo-700" onClick={(e) => e.stopPropagation()}>
                    {c.name}
                  </Link>
                  <div>
                    <Mono className="text-slate-400">{c.id}</Mono>
                  </div>
                </div>
              ),
            },
            { header: "Status", cell: (c) => <StatusBadge status={c.status} /> },
            {
              header: "Progress",
              className: "w-64",
              cell: (c) => (
                <div>
                  <Progress value={c.done} max={c.total} tone={c.status === "failed" ? "red" : c.status === "completed" ? "green" : c.status === "running" ? "indigo" : "gray"} />
                  <div className="mt-1 text-xs text-slate-500">
                    {compact(c.done)} / {compact(c.total)} · {pct(c.done, c.total)}
                  </div>
                </div>
              ),
            },
            { header: "Hosts/s", align: "right", cell: (c) => (c.status === "running" ? rate(c.hosts_per_second) : "—") },
            { header: "ETA", align: "right", cell: (c) => duration(c.eta_seconds) },
            { header: "WP verified", align: "right", cell: (c) => num(c.wordpress.verified) },
            { header: "Created", cell: (c) => <span className="text-slate-500">{ago(c.created_at)}</span> },
          ]}
        />
      </Card>
      <NewCampaignDialog
        open={creating}
        preselect={preselect}
        onClose={() => {
          setCreating(false);
          if (preselect) router.replace("/campaigns");
        }}
        onCreated={(id) => {
          // Navigate straight to the new campaign; going through onClose would also
          // replace the URL with /campaigns (when opened via ?new=) and cancel this push.
          setCreating(false);
          router.push(`/campaigns/${id}`);
        }}
      />
    </>
  );
}

export default function CampaignsPage() {
  return (
    <Suspense>
      <CampaignsInner />
    </Suspense>
  );
}

function NewCampaignDialog({
  open,
  onClose,
  onCreated,
  preselect,
}: {
  open: boolean;
  onClose: () => void;
  onCreated: (id: string) => void;
  preselect: string | null;
}) {
  const toast = useToast();
  const ready = useDatasets({ status: "ready" });
  const [name, setName] = useState("");
  const [picked, setPicked] = useState<string[]>(preselect ? [preselect] : []);
  const [components, setComponents] = useState(true);
  const [onlyNew, setOnlyNew] = useState(false);
  useEffect(() => {
    if (open && preselect) setPicked((p) => (p.includes(preselect) ? p : [...p, preselect]));
  }, [open, preselect]);

  const create = useAction(
    () => createCampaign({ name, dataset_ids: picked, options: { components, only_new: onlyNew } }),
    [["campaigns"], ["stats"]],
    (c) => {
      toast(`Campaign “${c.name}” queued`);
      onCreated(c.id);
    },
  );
  const total = ready.items.filter((d) => picked.includes(d.id)).reduce((s, d) => s + d.domains, 0);

  return (
    <Dialog
      open={open}
      onClose={onClose}
      title="New campaign"
      footer={
        <>
          <Button onClick={onClose}>Cancel</Button>
          <Button variant="primary" busy={create.isPending} disabled={!name || picked.length === 0} onClick={() => create.mutate(undefined)}>
            Start campaign
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <Field label="Name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} placeholder="e.g. org WP pass 2" autoFocus />}</Field>
        <fieldset>
          <legend className="mb-1 text-xs font-medium text-slate-700">Datasets (ready only)</legend>
          <div className="max-h-52 divide-y divide-slate-100 overflow-y-auto rounded-md border border-slate-200">
            {ready.isLoading && <p className="p-3 text-sm text-slate-500">Loading…</p>}
            {!ready.isLoading && ready.items.length === 0 && <p className="p-3 text-sm text-slate-500">No ready datasets. Add one first.</p>}
            {ready.items.map((d) => (
              <label key={d.id} className="flex cursor-pointer items-center gap-3 px-3 py-2 text-sm hover:bg-slate-50">
                <input
                  type="checkbox"
                  className="h-4 w-4 rounded border-slate-300 text-indigo-600"
                  checked={picked.includes(d.id)}
                  onChange={(e) => setPicked((p) => (e.target.checked ? [...p, d.id] : p.filter((x) => x !== d.id)))}
                />
                <span className="flex-1 truncate">{d.name}</span>
                <span className="tabular-nums text-slate-500">{compact(d.domains)}</span>
              </label>
            ))}
          </div>
          <p className="mt-1 text-xs text-slate-500">{picked.length ? `${num(total)} domains selected` : "Pick at least one dataset."}</p>
        </fieldset>
        <div className="space-y-2">
          <Checkbox label="Record plugins and themes" hint="Collect WordPress component slugs from asset URLs." checked={components} onChange={setComponents} />
          <Checkbox label="Only new hosts" hint="Skip hosts already scanned by an earlier campaign." checked={onlyNew} onChange={setOnlyNew} />
        </div>
        <ErrorNote error={create.error} />
      </div>
    </Dialog>
  );
}
