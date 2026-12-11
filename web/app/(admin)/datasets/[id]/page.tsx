"use client";
import Link from "next/link";
import { useParams, useRouter } from "next/navigation";
import { useState } from "react";
import { keys, useAction, useCampaigns, useDataset, useDatasetSample } from "@/lib/api/hooks";
import { deleteDataset } from "@/lib/api/endpoints";
import { Badge, Button, buttonClass, Card, ConfirmDialog, ErrorNote, KV, PageHeader, Stat, useToast } from "@/components/ui";
import { Mono, StatusBadge } from "@/components/domain";
import { bytes, dateTime, num } from "@/lib/format";

export default function DatasetPage() {
  const { id } = useParams<{ id: string }>();
  const router = useRouter();
  const toast = useToast();
  const { data: d, error, isLoading } = useDataset(id);
  const sample = useDatasetSample(id, d?.status === "ready");
  const campaigns = useCampaigns({});
  const [confirm, setConfirm] = useState(false);
  const del = useAction(() => deleteDataset(id), [["datasets"], keys.s3], () => {
    toast(`Deleted ${d?.name ?? id}`);
    router.replace("/datasets");
  });

  if (isLoading) return <p className="text-sm text-slate-500">Loading…</p>;
  if (error || !d)
    return (
      <>
        <PageHeader title="Dataset" />
        <ErrorNote error={error ?? "Not found"} />
        <Link href="/datasets" className="mt-4 inline-block text-sm text-indigo-600 hover:underline">
          ← Back to datasets
        </Link>
      </>
    );

  const usedBy = campaigns.items.filter((c) => c.dataset_ids.includes(d.id));
  return (
    <>
      <div className="mb-2 text-sm">
        <Link href="/datasets" className="text-slate-500 hover:text-slate-800">
          ← Datasets
        </Link>
      </div>
      <PageHeader
        title={d.name}
        subtitle={
          <span className="flex items-center gap-2">
            <StatusBadge status={d.status} /> <Badge>{d.source}</Badge> <Mono className="text-slate-400">{d.id}</Mono>
          </span>
        }
        actions={
          <>
            {d.status === "ready" && (
              <Link href={`/campaigns?new=${d.id}`} className={buttonClass("primary")}>
                Scan this dataset
              </Link>
            )}
            <Button variant="danger" onClick={() => setConfirm(true)}>
              Delete
            </Button>
          </>
        }
      />
      {d.status === "failed" && <ErrorNote error={`Import failed: ${d.error ?? "unknown error"}`} className="mb-4" />}
      {d.status === "importing" && (
        <div className="mb-4 rounded-md border border-sky-200 bg-sky-50 px-3 py-2 text-sm text-sky-800">Importing… this page updates when the import finishes.</div>
      )}

      <div className="grid grid-cols-2 gap-4 lg:grid-cols-4">
        <Stat label="Domains" value={num(d.domains)} />
        <Stat label="Duplicates removed" value={num(d.duplicates_removed)} />
        <Stat label="Invalid rows" value={num(d.invalid_rows)} tone={d.invalid_rows > 0 ? "warn" : "default"} />
        <Stat label="Size" value={bytes(d.bytes)} />
      </div>

      <div className="mt-6 grid gap-6 lg:grid-cols-2">
        <Card title="Details">
          <KV
            rows={[
              ["Created", dateTime(d.created_at)],
              ["Ready", dateTime(d.ready_at)],
              ["SHA-256", <Mono key="sha" className="break-all">{d.sha256 ?? "—"}</Mono>],
              ["S3 key", <Mono key="s3" className="break-all">{d.s3_key ?? "—"}</Mono>],
              [
                "Provenance",
                <span key="prov" className="space-x-3">
                  {Object.entries(d.provenance).map(([k, v]) => (
                    <span key={k}>
                      <span className="text-slate-500">{k}:</span> <Mono>{Array.isArray(v) ? v.join(", ") : String(v)}</Mono>
                    </span>
                  ))}
                </span>,
              ],
              [
                "Used by",
                usedBy.length ? (
                  <span key="used" className="flex flex-wrap gap-2">
                    {usedBy.map((c) => (
                      <Link key={c.id} href={`/campaigns/${c.id}`} className="text-indigo-600 hover:underline">
                        {c.name}
                      </Link>
                    ))}
                  </span>
                ) : (
                  "No campaigns"
                ),
              ],
            ]}
          />
        </Card>
        <Card title="Sample domains">
          {d.status !== "ready" ? (
            <p className="text-sm text-slate-500">Available once the import is ready.</p>
          ) : sample.isLoading ? (
            <p className="text-sm text-slate-500">Loading…</p>
          ) : (
            <>
              <ErrorNote error={sample.error} />
              <ul className="columns-2 gap-6 font-mono text-xs text-slate-700">
                {sample.data?.domains.map((x) => (
                  <li key={x} className="py-0.5">
                    {x}
                  </li>
                ))}
              </ul>
            </>
          )}
        </Card>
      </div>

      <ConfirmDialog
        open={confirm}
        onClose={() => {
          setConfirm(false);
          del.reset();
        }}
        onConfirm={() => del.mutate(undefined)}
        title="Delete dataset?"
        confirmLabel="Delete dataset"
        danger
        busy={del.isPending}
        error={del.error}
      >
        <p>
          <strong>{d.name}</strong> ({num(d.domains)} domains) will be removed. Scan results already collected are kept. A dataset used by a
          running or paused campaign can’t be deleted.
        </p>
      </ConfirmDialog>
    </>
  );
}
