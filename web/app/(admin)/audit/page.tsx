"use client";
import { useAudit } from "@/lib/api/hooks";
import { Badge, Card, PageHeader } from "@/components/ui";
import { DataTable, Mono } from "@/components/domain";
import { ago, dateTime } from "@/lib/format";

function details(d: unknown): string {
  if (d === null || d === undefined) return "";
  if (typeof d !== "object") return String(d);
  const entries = Object.entries(d as Record<string, unknown>);
  return entries.map(([k, v]) => `${k}=${typeof v === "object" ? JSON.stringify(v) : String(v)}`).join("  ");
}

export default function AuditPage() {
  const list = useAudit();
  return (
    <>
      <PageHeader title="Audit log" subtitle="Every change made through the API, newest first." />
      <Card pad={false}>
        <DataTable
          rows={list.items}
          rowKey={(a) => a.id}
          isLoading={list.isLoading}
          error={list.error}
          hasMore={list.hasNextPage}
          onMore={() => list.fetchNextPage()}
          loadingMore={list.isFetchingNextPage}
          empty="No audit entries yet."
          columns={[
            {
              header: "When",
              cell: (a) => (
                <span className="whitespace-nowrap text-slate-600" title={dateTime(a.created_at)}>
                  {ago(a.created_at)}
                </span>
              ),
            },
            { header: "Actor", cell: (a) => a.actor },
            { header: "Action", cell: (a) => <Badge tone="indigo">{a.action}</Badge> },
            { header: "Target", cell: (a) => <Mono className="text-slate-700">{a.target ?? "—"}</Mono> },
            { header: "Details", cell: (a) => <Mono className="text-slate-500">{details(a.details) || "—"}</Mono> },
          ]}
        />
      </Card>
    </>
  );
}
