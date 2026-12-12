"use client";
import Link from "next/link";
import type { Asset } from "@/lib/api/schemas";
import { ago } from "@/lib/format";
import { Badge, cx } from "./ui";
import { useTechNames } from "./tech-names";

export function StatusBadge({ status }: { status: number | null }) {
  if (status === null) return <Badge>—</Badge>;
  const tone = status < 300 ? "green" : status < 400 ? "beam" : status < 500 ? "amber" : "red";
  return <Badge tone={tone}>{status}</Badge>;
}

export function CMSBadge({ asset }: { asset: Asset }) {
  const names = useTechNames();
  if (!asset.cms) return null;
  const v = asset.tech_versions[asset.cms];
  return (
    <Badge tone="beam" className={cx(asset.cms_verdict === "probable" && "border border-dashed border-beam-500/60 ring-0")} title={asset.cms_verdict === "probable" ? "Probable: weaker evidence" : "Verified"}>
      {names(asset.cms)}
      {v && <span className="font-mono opacity-80">{v}</span>}
      {asset.cms_verdict === "probable" && <span className="opacity-70">?</span>}
    </Badge>
  );
}

export function TLSBadge({ asset }: { asset: Asset }) {
  if (!asset.tls) return <Badge title="Answered over plain HTTP">http</Badge>;
  return asset.tls.valid ? (
    <Badge tone="green" title={`Certificate by ${asset.tls.issuer ?? "unknown issuer"}`}>
      TLS
    </Badge>
  ) : (
    <Badge tone="red" title={asset.tls.problem ? `Certificate problem: ${asset.tls.problem.replace(/_/g, " ")}` : "Certificate problem"}>
      TLS {asset.tls.problem?.replace(/_/g, " ") ?? "invalid"}
    </Badge>
  );
}

export function AssetCard({ asset }: { asset: Asset }) {
  const names = useTechNames();
  const others = asset.techs.filter((t) => t !== asset.cms);
  return (
    <article className="rounded-xl border border-ink-200 bg-white p-4 transition hover:border-ink-300 dark:border-ink-800 dark:bg-ink-900/60 dark:hover:border-ink-700">
      <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
        <Link href={`/host/${encodeURIComponent(asset.host)}`} className="font-mono text-[15px] font-semibold text-ink-900 hover:text-beam-700 dark:text-ink-50 dark:hover:text-beam-300">
          {asset.host}
        </Link>
        <StatusBadge status={asset.status} />
        <CMSBadge asset={asset} />
        {others.map((t) => (
          <Badge key={t}>
            {names(t)}
            {asset.tech_versions[t] && <span className="font-mono opacity-80">{asset.tech_versions[t]}</span>}
          </Badge>
        ))}
        <span className="ml-auto text-xs text-ink-500" title={asset.last_seen}>
          {ago(asset.last_seen)}
        </span>
      </div>
      <dl className="mt-2 grid grid-cols-[auto_1fr] gap-x-3 gap-y-0.5 text-sm sm:grid-cols-[auto_1fr_auto_1fr]">
        <dt className="text-ink-500">IP</dt>
        <dd className="font-mono text-ink-800 dark:text-ink-200">{asset.ip ?? "—"}</dd>
        <dt className="text-ink-500">Server</dt>
        <dd className="truncate font-mono text-ink-800 dark:text-ink-200">{asset.server ?? "—"}</dd>
        {asset.powered_by && (
          <>
            <dt className="text-ink-500">Powered by</dt>
            <dd className="truncate font-mono text-ink-800 dark:text-ink-200">{asset.powered_by}</dd>
          </>
        )}
        <dt className="text-ink-500">Certificate</dt>
        <dd className="flex min-w-0 items-center gap-2">
          <TLSBadge asset={asset} />
          {asset.tls?.issuer && <span className="truncate text-ink-600 dark:text-ink-300">{asset.tls.issuer}</span>}
        </dd>
      </dl>
      {asset.components.length > 0 && (
        <div className="mt-2 flex flex-wrap gap-1">
          {asset.components.slice(0, 12).map((c) => (
            <Badge key={c} tone="violet">
              {c.replace(/^plugin:/, "").replace(/^theme:/, "theme · ")}
            </Badge>
          ))}
          {asset.components.length > 12 && <Badge>+{asset.components.length - 12}</Badge>}
        </div>
      )}
    </article>
  );
}
