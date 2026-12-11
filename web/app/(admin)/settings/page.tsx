"use client";
import { useDeferredValue, useEffect, useState } from "react";
import { keys, useAction, useOptOut, useSettings } from "@/lib/api/hooks";
import { addOptOut, deleteOptOut, updateSettings } from "@/lib/api/endpoints";
import type { OptOut, ScannerSettings } from "@/lib/api/schemas";
import { Button, Card, ConfirmDialog, ErrorNote, Field, Input, PageHeader, useToast } from "@/components/ui";
import { DataTable, Mono } from "@/components/domain";
import { ago } from "@/lib/format";

export default function SettingsPage() {
  return (
    <>
      <PageHeader title="Settings & opt-out" subtitle="How the scanner identifies itself and how hard it pushes, plus domains it must never scan." />
      <div className="grid gap-6 xl:grid-cols-2">
        <ScannerSettingsCard />
        <OptOutCard />
      </div>
    </>
  );
}

function ScannerSettingsCard() {
  const toast = useToast();
  const { data, error, isLoading } = useSettings();
  const [s, setS] = useState<ScannerSettings | null>(null);
  useEffect(() => {
    if (data && !s) setS(data);
  }, [data, s]);
  const save = useAction((v: ScannerSettings) => updateSettings(v), [keys.settings], (r) => {
    setS(r);
    toast("Scanner settings saved");
  });
  const dirty = !!s && !!data && JSON.stringify(s) !== JSON.stringify(data);
  const set = <K extends keyof ScannerSettings>(k: K, v: ScannerSettings[K]) => setS((x) => (x ? { ...x, [k]: v } : x));

  return (
    <Card title="Scanner">
      {isLoading || !s ? (
        <>
          <ErrorNote error={error} />
          {!error && <p className="text-sm text-slate-500">Loading…</p>}
        </>
      ) : (
        <form
          className="space-y-4"
          onSubmit={(e) => {
            e.preventDefault();
            save.mutate(s);
          }}
        >
          <Field label="User-Agent" hint="Sent with every request. Include a URL so site owners can find out who you are.">
            {(id) => <Input id={id} value={s.user_agent} onChange={(e) => set("user_agent", e.target.value)} className="font-mono" />}
          </Field>
          <div className="grid gap-3 sm:grid-cols-2">
            <Field label="Info URL" hint="Page explaining the scan and how to opt out.">
              {(id) => <Input id={id} type="url" value={s.info_url} onChange={(e) => set("info_url", e.target.value)} />}
            </Field>
            <Field label="Abuse email">{(id) => <Input id={id} type="email" value={s.abuse_email} onChange={(e) => set("abuse_email", e.target.value)} />}</Field>
          </div>
          <div className="grid gap-3 sm:grid-cols-3">
            <Field label="Per-IP limit" hint="Concurrent requests per destination IP.">
              {(id) => <Input id={id} type="number" min={1} max={64} value={s.per_ip_limit} onChange={(e) => set("per_ip_limit", Number(e.target.value))} />}
            </Field>
            <Field label="Timeout (ms)">
              {(id) => <Input id={id} type="number" min={500} max={60000} step={500} value={s.timeout_ms} onChange={(e) => set("timeout_ms", Number(e.target.value))} />}
            </Field>
            <Field label="Max body (KB)" hint="Bytes read per page.">
              {(id) => <Input id={id} type="number" min={1} max={4096} value={s.max_body_kb} onChange={(e) => set("max_body_kb", Number(e.target.value))} />}
            </Field>
          </div>
          <ErrorNote error={save.error} />
          <div className="flex justify-end gap-2">
            {dirty && (
              <Button
                type="button"
                variant="ghost"
                onClick={() => {
                  setS(data!);
                  save.reset();
                }}
              >
                Discard
              </Button>
            )}
            <Button type="submit" variant="primary" disabled={!dirty} busy={save.isPending}>
              Save
            </Button>
          </div>
        </form>
      )}
    </Card>
  );
}

function OptOutCard() {
  const toast = useToast();
  const [q, setQ] = useState("");
  const list = useOptOut(useDeferredValue(q.trim().toLowerCase()));
  const [pattern, setPattern] = useState("");
  const [reason, setReason] = useState("");
  const [removing, setRemoving] = useState<OptOut | null>(null);
  const add = useAction(() => addOptOut(pattern.trim(), reason.trim()), [["optout"], keys.audit], (o) => {
    toast(`${o.pattern} opted out`);
    setPattern("");
    setReason("");
  });
  const del = useAction((id: string) => deleteOptOut(id), [["optout"], keys.audit], () => {
    toast(`${removing?.pattern} removed from opt-out`);
    setRemoving(null);
  });

  return (
    <Card title="Opt-out list" pad={false}>
      <form
        className="space-y-3 border-b border-slate-100 p-4"
        onSubmit={(e) => {
          e.preventDefault();
          add.mutate(undefined);
        }}
      >
        <div className="grid gap-3 sm:grid-cols-[1fr_1fr_auto] sm:items-end">
          <Field label="Domain or *.domain">{(id) => <Input id={id} value={pattern} onChange={(e) => setPattern(e.target.value)} placeholder="example.com" />}</Field>
          <Field label="Reason">{(id) => <Input id={id} value={reason} onChange={(e) => setReason(e.target.value)} placeholder="owner request" />}</Field>
          <Button type="submit" variant="primary" disabled={!pattern.trim()} busy={add.isPending}>
            Add
          </Button>
        </div>
        <ErrorNote error={add.error} />
      </form>
      <div className="px-4 pt-3">
        <Input aria-label="Search opt-outs" placeholder="Search…" value={q} onChange={(e) => setQ(e.target.value)} className="w-64" />
      </div>
      <DataTable
        rows={list.items}
        rowKey={(o) => o.id}
        isLoading={list.isLoading}
        error={list.error}
        hasMore={list.hasNextPage}
        onMore={() => list.fetchNextPage()}
        loadingMore={list.isFetchingNextPage}
        empty={q ? "No matching opt-outs." : "No opt-outs yet."}
        columns={[
          { header: "Pattern", cell: (o) => <Mono className="text-sm text-slate-900">{o.pattern}</Mono> },
          { header: "Reason", cell: (o) => <span className="text-slate-600">{o.reason ?? "—"}</span> },
          { header: "Added", cell: (o) => <span className="whitespace-nowrap text-slate-500">{ago(o.created_at)}</span> },
          {
            header: "",
            align: "right",
            cell: (o) => (
              <Button size="sm" variant="ghost" onClick={() => setRemoving(o)}>
                Remove
              </Button>
            ),
          },
        ]}
      />
      <ConfirmDialog
        open={!!removing}
        onClose={() => {
          setRemoving(null);
          del.reset();
        }}
        onConfirm={() => removing && del.mutate(removing.id)}
        title="Remove opt-out?"
        confirmLabel="Remove"
        danger
        busy={del.isPending}
        error={del.error}
      >
        <p>
          <Mono className="text-sm">{removing?.pattern}</Mono> becomes scannable again in future campaigns.
        </p>
      </ConfirmDialog>
    </Card>
  );
}
