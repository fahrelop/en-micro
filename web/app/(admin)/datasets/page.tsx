"use client";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { keys, useAction, useDatasets, useS3Objects } from "@/lib/api/hooks";
import { importS3Dataset, importURLDataset, previewDataset, uploadDataset } from "@/lib/api/endpoints";
import type { DatasetPreview } from "@/lib/api/schemas";
import { Badge, Button, Card, Dialog, ErrorNote, Field, Input, PageHeader, Select, Tabs, useToast } from "@/components/ui";
import { DataTable, FilterBar, Mono, StatusBadge } from "@/components/domain";
import { ago, bytes, compact, num } from "@/lib/format";

export default function DatasetsPage() {
  const [status, setStatus] = useState("");
  const [q, setQ] = useState("");
  const [adding, setAdding] = useState(false);
  const list = useDatasets({ status, q });
  const router = useRouter();

  return (
    <>
      <PageHeader
        title="Datasets"
        subtitle="Domain lists that campaigns scan. Imports are de-duplicated and stored in S3."
        actions={
          <Button variant="primary" onClick={() => setAdding(true)}>
            Add dataset
          </Button>
        }
      />
      <Card pad={false}>
        <FilterBar>
          <Field label="Status">
            {(id) => (
              <Select id={id} value={status} onChange={(e) => setStatus(e.target.value)} className="w-36">
                <option value="">Any</option>
                <option value="importing">Importing</option>
                <option value="ready">Ready</option>
                <option value="failed">Failed</option>
              </Select>
            )}
          </Field>
          <Field label="Search">{(id) => <Input id={id} placeholder="Name or ID" value={q} onChange={(e) => setQ(e.target.value)} className="w-64" />}</Field>
        </FilterBar>
        <DataTable
          rows={list.items}
          rowKey={(d) => d.id}
          isLoading={list.isLoading}
          error={list.error}
          hasMore={list.hasNextPage}
          onMore={() => list.fetchNextPage()}
          loadingMore={list.isFetchingNextPage}
          onRowClick={(d) => router.push(`/datasets/${d.id}`)}
          empty={status || q ? "No datasets match these filters." : "No datasets yet. Add one to start scanning."}
          columns={[
            {
              header: "Name",
              cell: (d) => (
                <div>
                  <Link href={`/datasets/${d.id}`} className="font-medium text-slate-900 hover:text-indigo-700" onClick={(e) => e.stopPropagation()}>
                    {d.name}
                  </Link>
                  <div>
                    <Mono className="text-slate-400">{d.id}</Mono>
                  </div>
                </div>
              ),
            },
            { header: "Source", cell: (d) => <Badge>{d.source}</Badge> },
            { header: "Status", cell: (d) => <StatusBadge status={d.status} /> },
            { header: "Domains", align: "right", cell: (d) => (d.status === "failed" ? "—" : num(d.domains)) },
            { header: "Size", align: "right", cell: (d) => bytes(d.bytes) },
            { header: "Created", cell: (d) => <span className="text-slate-500">{ago(d.created_at)}</span> },
          ]}
        />
      </Card>
      <AddDatasetDialog open={adding} onClose={() => setAdding(false)} />
    </>
  );
}

type Tab = "upload" | "s3" | "url";

function AddDatasetDialog({ open, onClose }: { open: boolean; onClose: () => void }) {
  const [tab, setTab] = useState<Tab>("upload");
  return (
    <Dialog open={open} onClose={onClose} title="Add dataset" wide>
      <Tabs<Tab>
        value={tab}
        onChange={setTab}
        tabs={[
          { value: "upload", label: "Upload file" },
          { value: "s3", label: "From S3" },
          { value: "url", label: "From URL" },
        ]}
      />
      {tab === "upload" && <UploadTab onDone={onClose} />}
      {tab === "s3" && <S3Tab onDone={onClose} />}
      {tab === "url" && <URLTab onDone={onClose} />}
    </Dialog>
  );
}

const baseName = (f: string) => f.replace(/\.(txt|csv)(\.gz)?$/i, "");

function UploadTab({ onDone }: { onDone: () => void }) {
  const toast = useToast();
  const [file, setFile] = useState<File | null>(null);
  const [name, setName] = useState("");
  const [preview, setPreview] = useState<DatasetPreview | null>(null);
  const [column, setColumn] = useState<string>("");
  const [previewErr, setPreviewErr] = useState<unknown>(null);
  const [previewing, setPreviewing] = useState(false);
  const upload = useAction(
    () => uploadDataset(file!, name, preview?.format === "csv" ? column : null),
    [["datasets"], keys.s3],
    (d) => {
      toast(`Importing ${d.name}`);
      onDone();
    },
  );

  async function choose(f: File | null) {
    setFile(f);
    setPreview(null);
    setPreviewErr(null);
    upload.reset();
    if (!f) return;
    if (!name) setName(baseName(f.name));
    setPreviewing(true);
    try {
      const p = await previewDataset(f);
      setPreview(p);
      setColumn(p.suggested_column ?? p.columns[0] ?? "");
    } catch (e) {
      setPreviewErr(e);
    } finally {
      setPreviewing(false);
    }
  }

  const colIdx = preview ? preview.columns.indexOf(column) : -1;
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        upload.mutate(undefined);
      }}
    >
      <Field label="File" hint="One domain per line (.txt) or a CSV with a domain column. Gzip (.gz) is accepted.">
        {(id) => (
          <input
            id={id}
            type="file"
            accept=".txt,.csv,.gz,text/plain,text/csv"
            onChange={(e) => choose(e.target.files?.[0] ?? null)}
            className="block w-full text-sm text-slate-700 file:mr-3 file:rounded-md file:border file:border-slate-300 file:bg-white file:px-3 file:py-1.5 file:text-sm file:font-medium hover:file:bg-slate-50"
          />
        )}
      </Field>
      {previewing && <p className="text-sm text-slate-500">Reading file…</p>}
      <ErrorNote error={previewErr} />
      {preview && (
        <div className="space-y-3">
          {preview.format === "csv" && (
            <Field label="Domain column" hint={preview.suggested_column ? `Suggested: ${preview.suggested_column}` : "No column looked like domains; pick one."}>
              {(id) => (
                <Select id={id} value={column} onChange={(e) => setColumn(e.target.value)} className="w-56">
                  {preview.columns.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ))}
                </Select>
              )}
            </Field>
          )}
          <div className="overflow-x-auto rounded-md border border-slate-200">
            <table className="w-full text-xs">
              <thead className="bg-slate-50 text-slate-500">
                <tr>
                  {preview.columns.map((c, i) => (
                    <th key={c} className={`px-3 py-1.5 text-left font-medium ${i === colIdx ? "bg-indigo-50 text-indigo-700" : ""}`}>
                      {c}
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {preview.rows.map((r, i) => (
                  <tr key={i} className="border-t border-slate-100">
                    {preview.columns.map((_, j) => (
                      <td key={j} className={`px-3 py-1 font-mono ${j === colIdx ? "bg-indigo-50/50 text-slate-900" : "text-slate-500"}`}>
                        {r[j] ?? ""}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          <p className="text-xs text-slate-500">
            Preview of the first {preview.rows.length} rows ({preview.format.toUpperCase()}).
          </p>
        </div>
      )}
      <Field label="Dataset name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} required placeholder="e.g. id-ccTLD-2026-12" />}</Field>
      <ErrorNote error={upload.error} />
      <div className="flex justify-end">
        <Button type="submit" variant="primary" disabled={!file || !preview || !name} busy={upload.isPending}>
          Upload and import
        </Button>
      </div>
    </form>
  );
}

function S3Tab({ onDone }: { onDone: () => void }) {
  const toast = useToast();
  const objs = useS3Objects(true);
  const [names, setNames] = useState<Record<string, string>>({});
  const imp = useAction((key: string) => importS3Dataset(key, names[key]), [["datasets"], keys.s3], (d) => {
    toast(`Importing ${d.name}`);
    onDone();
  });
  return (
    <div className="space-y-3">
      <p className="text-sm text-slate-500">
        Files under <Mono>internet-map/datasets/</Mono> in the bucket. Imported files link to their dataset.
      </p>
      <ErrorNote error={objs.error || imp.error} />
      <div className="divide-y divide-slate-100 rounded-md border border-slate-200">
        {objs.isLoading && <p className="p-4 text-sm text-slate-500">Loading…</p>}
        {objs.items.map((o) => (
          <div key={o.key} className="flex flex-wrap items-center gap-3 px-3 py-2.5">
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-medium text-slate-900">{o.name}</div>
              <div className="truncate text-xs text-slate-500">
                <Mono>{o.key}</Mono> · {bytes(o.bytes)} · {o.format}
                {o.compressed ? " (gzip)" : ""} · {ago(o.last_modified)}
              </div>
            </div>
            {o.imported_dataset_id ? (
              <Link href={`/datasets/${o.imported_dataset_id}`} className="text-xs font-medium text-indigo-600 hover:underline" onClick={onDone}>
                Imported → view
              </Link>
            ) : (
              <div className="flex items-center gap-2">
                <Input
                  aria-label={`Name for ${o.name}`}
                  placeholder={baseName(o.name)}
                  value={names[o.key] ?? ""}
                  onChange={(e) => setNames((n) => ({ ...n, [o.key]: e.target.value }))}
                  small
                  className="w-44"
                />
                <Button size="sm" variant="primary" busy={imp.isPending && imp.variables === o.key} onClick={() => imp.mutate(o.key)}>
                  Import
                </Button>
              </div>
            )}
          </div>
        ))}
      </div>
      {objs.hasNextPage && (
        <Button size="sm" onClick={() => objs.fetchNextPage()} busy={objs.isFetchingNextPage}>
          Load more
        </Button>
      )}
    </div>
  );
}

function URLTab({ onDone }: { onDone: () => void }) {
  const toast = useToast();
  const [url, setURL] = useState("");
  const [name, setName] = useState("");
  const imp = useAction(() => importURLDataset(url, name), [["datasets"]], (d) => {
    toast(`Importing ${d.name} (${compact(d.domains)} domains expected)`);
    onDone();
  });
  return (
    <form
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        imp.mutate(undefined);
      }}
    >
      <p className="text-sm text-slate-500">Import a third-party domain feed. The controller downloads it, so the URL must be reachable from the server.</p>
      <Field label="Feed URL" hint="https:// only; .txt, .csv or .gz">
        {(id) => <Input id={id} type="url" value={url} onChange={(e) => setURL(e.target.value)} required placeholder="https://example.org/feeds/list.txt.gz" />}
      </Field>
      <Field label="Dataset name">{(id) => <Input id={id} value={name} onChange={(e) => setName(e.target.value)} required />}</Field>
      <ErrorNote error={imp.error} />
      <div className="flex justify-end">
        <Button type="submit" variant="primary" busy={imp.isPending} disabled={!url || !name}>
          Import feed
        </Button>
      </div>
    </form>
  );
}
