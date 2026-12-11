"use client";
import { useDeferredValue, useState } from "react";
import { useWordPress, useWordPressSummary } from "@/lib/api/hooks";
import { wordPressExportURL, type WordPressFilters } from "@/lib/api/endpoints";
import { Badge, Button, buttonClass, Card, ErrorNote, Field, Input, PageHeader, Select, Stat } from "@/components/ui";
import { BarBreakdown } from "@/components/charts";
import { DataTable, FilterBar, Mono, StatusBadge } from "@/components/domain";
import { ago, num } from "@/lib/format";

export default function WordPressPage() {
  const summary = useWordPressSummary();
  const [verdict, setVerdict] = useState("");
  const [version, setVersion] = useState("");
  const [component, setComponent] = useState("");
  const [q, setQ] = useState("");
  const filters: WordPressFilters = {
    verdict,
    version: useDeferredValue(version.trim()),
    component: useDeferredValue(component.trim()),
    q: useDeferredValue(q.trim().toLowerCase()),
  };
  const list = useWordPress(filters);
  const s = summary.data;
  const filtered = Object.values(filters).some(Boolean);

  return (
    <>
      <PageHeader
        title="WordPress inventory"
        subtitle="One row per canonical host, from its latest observation."
        actions={
          <a href={wordPressExportURL(filters)} download className={buttonClass()}>
            {filtered ? "Export filtered CSV" : "Export CSV"}
          </a>
        }
      />
      <ErrorNote error={summary.error} className="mb-4" />
      <div className="grid gap-6 lg:grid-cols-3">
        <div className="space-y-4">
          <Stat label="Sites in inventory" value={s ? num(s.total) : "—"} />
          <Stat label="Distinct versions" value={s ? num(s.by_version.length) : "—"} sub="grouped by major.minor" />
        </div>
        <Card title="By version">
          <BarBreakdown
            data={(s?.by_version ?? []).slice(0, 10).map((v) => ({ label: v.version, value: v.count }))}
            total={s?.total}
            labelWidth="w-16"
          />
        </Card>
        <Card title="Top components">
          <BarBreakdown data={(s?.top_components ?? []).slice(0, 10).map((c) => ({ label: c.name, value: c.count }))} labelWidth="w-40" />
        </Card>
      </div>

      <Card pad={false} className="mt-6">
        <FilterBar>
          <Field label="Verdict">
            {(id) => (
              <Select id={id} value={verdict} onChange={(e) => setVerdict(e.target.value)} className="w-36">
                <option value="">Any</option>
                <option value="verified">Verified</option>
                <option value="probable">Probable</option>
              </Select>
            )}
          </Field>
          <Field label="Version prefix">{(id) => <Input id={id} value={version} onChange={(e) => setVersion(e.target.value)} placeholder="e.g. 6.6" className="w-32" />}</Field>
          <Field label="Component">
            {(id) => <Input id={id} value={component} onChange={(e) => setComponent(e.target.value)} placeholder="e.g. plugin:woocommerce" className="w-52" />}
          </Field>
          <Field label="Host contains">{(id) => <Input id={id} value={q} onChange={(e) => setQ(e.target.value)} className="w-48" />}</Field>
          {filtered && (
            <Button
              variant="ghost"
              onClick={() => {
                setVerdict("");
                setVersion("");
                setComponent("");
                setQ("");
              }}
            >
              Clear
            </Button>
          )}
        </FilterBar>
        <DataTable
          rows={list.items}
          rowKey={(w) => w.host}
          isLoading={list.isLoading}
          error={list.error}
          hasMore={list.hasNextPage}
          onMore={() => list.fetchNextPage()}
          loadingMore={list.isFetchingNextPage}
          empty="No sites match these filters."
          columns={[
            {
              header: "Host",
              cell: (w) => (
                <a href={`https://${w.host}/`} target="_blank" rel="noreferrer noopener" className="font-mono text-sm text-slate-900 hover:text-indigo-700">
                  {w.host}
                </a>
              ),
            },
            { header: "Verdict", cell: (w) => <StatusBadge status={w.verdict} /> },
            { header: "Version", cell: (w) => w.version ?? <span className="text-slate-400">—</span> },
            {
              header: "Components",
              cell: (w) => (
                <span className="flex max-w-md flex-wrap gap-1">
                  {w.components.length === 0 && <span className="text-slate-400">—</span>}
                  {w.components.slice(0, 4).map((c) => (
                    <button key={c} onClick={() => setComponent(c)} title={`Filter by ${c}`}>
                      <Badge>{c}</Badge>
                    </button>
                  ))}
                  {w.components.length > 4 && <span className="text-xs text-slate-500">+{w.components.length - 4}</span>}
                </span>
              ),
            },
            { header: "Server", cell: (w) => <span className="text-slate-600">{w.server ?? "—"}</span> },
            { header: "IP", cell: (w) => <Mono className="text-slate-600">{w.ip ?? "—"}</Mono> },
            { header: "Last seen", cell: (w) => <span className="whitespace-nowrap text-slate-500">{ago(w.last_seen)}</span> },
          ]}
        />
      </Card>
    </>
  );
}
