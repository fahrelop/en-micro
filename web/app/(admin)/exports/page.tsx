"use client";
import { useAction, useExports } from "@/lib/api/hooks";
import { createExport } from "@/lib/api/endpoints";
import { Button, Card, ErrorNote, PageHeader, useToast } from "@/components/ui";
import { DataTable, Mono, StatusBadge } from "@/components/domain";
import { ago, bytes, duration, num } from "@/lib/format";

export default function ExportsPage() {
  const toast = useToast();
  const list = useExports();
  const running = list.items.some((e) => e.status === "running");
  const create = useAction(() => createExport("wordpress-all-time"), [["exports"]], () => toast("Export started"));

  return (
    <>
      <PageHeader
        title="Exports"
        subtitle="Snapshots of the WordPress inventory written to S3 and verified by checksum."
        actions={
          <Button variant="primary" onClick={() => create.mutate(undefined)} busy={create.isPending} disabled={running} title={running ? "An export is already running" : undefined}>
            New all-time WordPress export
          </Button>
        }
      />
      <ErrorNote error={create.error} className="mb-4" />
      <Card pad={false}>
        <DataTable
          rows={list.items}
          rowKey={(e) => e.id}
          isLoading={list.isLoading}
          error={list.error}
          hasMore={list.hasNextPage}
          onMore={() => list.fetchNextPage()}
          loadingMore={list.isFetchingNextPage}
          empty="No exports yet."
          columns={[
            {
              header: "Export",
              cell: (e) => (
                <div>
                  <div className="font-medium text-slate-900">{e.kind}</div>
                  <Mono className="text-slate-400">{e.id}</Mono>
                </div>
              ),
            },
            { header: "Status", cell: (e) => <StatusBadge status={e.status} /> },
            { header: "Domains", align: "right", cell: (e) => num(e.domains) },
            { header: "Size", align: "right", cell: (e) => bytes(e.bytes) },
            {
              header: "S3 key / error",
              cell: (e) =>
                e.error ? (
                  <span className="text-sm text-red-700">{e.error}</span>
                ) : e.s3_key ? (
                  <div className="max-w-sm">
                    <Mono className="block truncate" >{e.s3_key}</Mono>
                    {e.sha256 && <Mono className="block truncate text-slate-400">sha256 {e.sha256}</Mono>}
                  </div>
                ) : (
                  <span className="text-slate-400">writing…</span>
                ),
            },
            { header: "Created", cell: (e) => <span className="whitespace-nowrap text-slate-500">{ago(e.created_at)}</span> },
            {
              header: "Took",
              align: "right",
              cell: (e) => (e.finished_at ? duration((Date.parse(e.finished_at) - Date.parse(e.created_at)) / 1000) : "—"),
            },
          ]}
        />
      </Card>
    </>
  );
}
