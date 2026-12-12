"use client";
import Link from "next/link";
import { use } from "react";
import { CMSBadge, StatusBadge, TLSBadge } from "@/components/asset";
import { QueryChip } from "@/components/query-bar";
import { useTechNames } from "@/components/tech-names";
import { Badge, Card, ErrorNote, Spinner, isCode } from "@/components/ui";
import { useHost } from "@/lib/api/hooks";
import { ago, date } from "@/lib/format";
import { quote } from "@/lib/query/highlight";

export default function HostPage({ params }: { params: Promise<{ host: string }> }) {
  const { host } = use(params);
  const h = decodeURIComponent(host);
  const res = useHost(h);
  const names = useTechNames();
  const a = res.data?.asset;
  return (
    <main className="mx-auto max-w-4xl px-4 py-8">
      <Link href="/search" className="text-sm text-ink-500 hover:text-ink-900 dark:hover:text-ink-100">← Search</Link>
      <h1 className="mt-2 break-all font-mono text-2xl font-semibold">{h}</h1>
      {res.isLoading && <Spinner className="mt-6 text-beam-500" />}
      {res.error && (
        <div className="mt-6">
          <ErrorNote error={isCode(res.error, "not_found") ? new Error("This host is not in the index: it never answered our scanner, or its owner opted out.") : res.error} />
        </div>
      )}
      {a && (
        <>
          <div className="mt-3 flex flex-wrap items-center gap-2">
            <StatusBadge status={a.status} />
            <CMSBadge asset={a} />
            <TLSBadge asset={a} />
            <span className="text-sm text-ink-500">seen {ago(a.last_seen)} · first seen {date(a.first_seen)}</span>
            {a.final_url && (
              <a href={a.final_url} rel="noopener noreferrer nofollow" target="_blank" className="ml-auto text-sm text-beam-700 underline dark:text-beam-300">
                Open site ↗
              </a>
            )}
          </div>
          <div className="mt-6 grid gap-4 md:grid-cols-2">
            <Card title="Network">
              <Rows rows={[["IP address", a.ip], ["Final URL", a.final_url], ["HTTP status", a.status?.toString() ?? null]]} />
            </Card>
            <Card title="Headers">
              <Rows rows={[["Server", a.server], ["X-Powered-By", a.powered_by], ["Content-Type", a.content_type]]} />
            </Card>
            <Card title="Software">
              {a.techs.length === 0 ? (
                <p className="text-sm text-ink-500">No CMS identified on the homepage.</p>
              ) : (
                <ul className="space-y-1.5">
                  {a.techs.map((t) => (
                    <li key={t} className="flex items-center justify-between gap-2 text-sm">
                      <span>
                        {names(t)} {a.tech_versions[t] && <span className="font-mono text-ink-500">{a.tech_versions[t]}</span>}
                      </span>
                      {t === a.cms && <Badge tone={a.cms_verdict === "verified" ? "green" : "amber"}>{a.cms_verdict}</Badge>}
                    </li>
                  ))}
                </ul>
              )}
              {a.components.length > 0 && (
                <div className="mt-3 flex flex-wrap gap-1">
                  {a.components.map((c) => (
                    <Badge key={c} tone="violet">{c}</Badge>
                  ))}
                </div>
              )}
            </Card>
            <Card title="Certificate">
              {a.tls ? (
                <Rows
                  rows={[
                    ["Subject", a.tls.subject ?? null],
                    ["Issuer", a.tls.issuer ?? null],
                    ["Valid until", date(a.tls.not_after)],
                    ["TLS version", a.tls.version],
                    ["Names (SANs)", String(a.tls.sans)],
                    ["Checks", a.tls.valid ? "passed" : `failed: ${a.tls.problem?.replace(/_/g, " ") ?? "unknown"}`],
                  ]}
                />
              ) : (
                <p className="text-sm text-ink-500">The site answered over plain HTTP.</p>
              )}
            </Card>
          </div>
          <h2 className="mt-8 text-sm font-semibold uppercase tracking-wide text-ink-500">Pivot</h2>
          <div className="mt-2 flex flex-wrap gap-2">
            {a.ip && <QueryChip q={`ip=${quote(a.ip)}`} label="Other sites on this IP" />}
            {a.ip && a.ip.includes(".") && <QueryChip q={`ip=${quote(a.ip.split(".").slice(0, 3).join(".") + ".0/24")}`} label="Same /24 network" />}
            {a.cms && <QueryChip q={`app=${quote(a.cms)}${a.tech_versions[a.cms] ? ` && version==${quote(a.tech_versions[a.cms])}` : ""}`} label="Same CMS and version" />}
            {a.tls?.issuer && <QueryChip q={`cert.issuer==${quote(a.tls.issuer)}`} label="Same certificate issuer" />}
          </div>
        </>
      )}
    </main>
  );
}

function Rows({ rows }: { rows: [string, string | null][] }) {
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
      {rows.map(([k, v]) => (
        <div key={k} className="contents">
          <dt className="text-ink-500">{k}</dt>
          <dd className="break-all font-mono text-ink-800 dark:text-ink-200">{v ?? "—"}</dd>
        </div>
      ))}
    </dl>
  );
}
