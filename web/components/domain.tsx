"use client";
// App-specific building blocks: status badges, the cursor-paginated table, campaign action rules.
import type { ReactNode } from "react";
import { Badge, Button, Empty, ErrorNote, Spinner, type Tone, cx } from "./ui";
import { humanize } from "@/lib/format";
import type { CampaignStatus } from "@/lib/api/schemas";

const STATUS_TONES: Record<string, Tone> = {
  // campaigns
  queued: "gray", running: "blue", paused: "amber", stopping: "amber", stopped: "gray", completed: "green", failed: "red",
  // datasets / exports
  importing: "blue", ready: "green", verified: "green",
  // verdicts
  probable: "amber", no_evidence: "gray", unknown: "gray",
  // droplets
  new: "blue", active: "green", off: "gray", archive: "gray",
  // outcomes
  http_response: "green", nxdomain: "gray", invalid: "gray", blocked: "indigo",
  timeout: "amber", dns_temporary: "amber", transport: "amber", tls: "amber", redirect_limit: "amber", rate_limited: "amber",
};
const LIVE = new Set(["running", "importing", "stopping", "new"]);

/** Status is always a text label; colour only reinforces it. */
export function StatusBadge({ status }: { status: string }) {
  return (
    <Badge tone={STATUS_TONES[status] ?? "gray"} dot={LIVE.has(status)}>
      {humanize(status)}
    </Badge>
  );
}

export function OnlineBadge({ online }: { online: boolean }) {
  return (
    <Badge tone={online ? "green" : "gray"} dot>
      {online ? "online" : "offline"}
    </Badge>
  );
}

/** Which campaign actions the contract allows from each status (mirrors the controller's state machine). */
export function campaignActions(status: CampaignStatus) {
  return {
    pause: status === "running" || status === "queued",
    resume: status === "paused",
    stop: status === "running" || status === "paused" || status === "queued",
  };
}

export type Column<T> = {
  header: ReactNode;
  cell: (row: T) => ReactNode;
  className?: string;
  align?: "left" | "right";
};

export function DataTable<T>({
  columns,
  rows,
  rowKey,
  isLoading,
  error,
  empty = "Nothing here yet.",
  hasMore,
  onMore,
  loadingMore,
  onRowClick,
  rowClassName,
}: {
  columns: Column<T>[];
  rows: T[];
  rowKey: (r: T) => string;
  isLoading?: boolean;
  error?: unknown;
  empty?: ReactNode;
  hasMore?: boolean;
  onMore?: () => void;
  loadingMore?: boolean;
  onRowClick?: (r: T) => void;
  rowClassName?: (r: T) => string | undefined;
}) {
  return (
    <div>
      <ErrorNote error={error} className="m-4" />
      <div className="overflow-x-auto">
        <table className="w-full text-sm">
          <thead>
            <tr className="border-b border-slate-200 bg-slate-50 text-left text-xs font-medium uppercase tracking-wide text-slate-500">
              {columns.map((c, i) => (
                <th key={i} className={cx("whitespace-nowrap px-4 py-2 font-medium", c.align === "right" && "text-right", c.className)}>
                  {c.header}
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr
                key={rowKey(r)}
                onClick={onRowClick ? () => onRowClick(r) : undefined}
                className={cx("border-b border-slate-100 last:border-0", onRowClick && "cursor-pointer hover:bg-slate-50", rowClassName?.(r))}
              >
                {columns.map((c, i) => (
                  <td key={i} className={cx("px-4 py-2.5 align-middle", c.align === "right" && "whitespace-nowrap text-right tabular-nums", c.className)}>
                    {c.cell(r)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {isLoading && rows.length === 0 && (
        <div className="flex items-center justify-center gap-2 py-10 text-sm text-slate-500">
          <Spinner /> Loading…
        </div>
      )}
      {!isLoading && !error && rows.length === 0 && <Empty>{empty}</Empty>}
      {hasMore && (
        <div className="border-t border-slate-100 p-3 text-center">
          <Button size="sm" onClick={onMore} busy={loadingMore}>
            Load more
          </Button>
        </div>
      )}
    </div>
  );
}

export function FilterBar({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap items-end gap-3 border-b border-slate-100 px-4 py-3">{children}</div>;
}

export function Mono({ children, className }: { children: ReactNode; className?: string }) {
  return <span className={cx("font-mono text-xs", className)}>{children}</span>;
}
