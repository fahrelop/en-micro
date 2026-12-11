"use client";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useDeferredValue, useState } from "react";
import { useCampaigns, useResults } from "@/lib/api/hooks";
import { OUTCOMES, type ScanResult } from "@/lib/api/schemas";
import { Badge, Card, Drawer, Field, Input, KV, PageHeader, Select } from "@/components/ui";
import { DataTable, FilterBar, Mono, StatusBadge } from "@/components/domain";
import { ago, dateTime, humanize, ms } from "@/lib/format";

function ResultsInner() {
  const params = useSearchParams();
  const [campaign, setCampaign] = useState(params.get("campaign_id") ?? "");
  const [outcome, setOutcome] = useState(params.get("outcome") ?? "");
  const [q, setQ] = useState("");
  const dq = useDeferredValue(q.trim().toLowerCase());
  const campaigns = useCampaigns({});
  const list = useResults({ campaign_id: campaign, outcome, q: dq });
  const [open, setOpen] = useState<ScanResult | null>(null);
  const name = (id: string) => campaigns.items.find((c) => c.id === id)?.name ?? id;

  return (
    <>
      <PageHeader title="Results" subtitle="Raw scan results, newest first. Click a row for headers, WordPress evidence and timing." />
      <Card pad={false}>
        <FilterBar>
          <Field label="Campaign">
            {(id) => (
              <Select id={id} value={campaign} onChange={(e) => setCampaign(e.target.value)} className="w-56">
                <option value="">Any</option>
                {campaigns.items.map((c) => (
                  <option key={c.id} value={c.id}>
                    {c.name}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Field label="Outcome">
            {(id) => (
              <Select id={id} value={outcome} onChange={(e) => setOutcome(e.target.value)} className="w-44">
                <option value="">Any</option>
                {OUTCOMES.map((o) => (
                  <option key={o} value={o}>
                    {humanize(o)}
                  </option>
                ))}
              </Select>
            )}
          </Field>
          <Field label="Host contains">{(id) => <Input id={id} value={q} onChange={(e) => setQ(e.target.value)} placeholder="e.g. shop" className="w-56" />}</Field>
        </FilterBar>
        <DataTable
          rows={list.items}
          rowKey={(r) => `${r.campaign_id}/${r.host}/${r.fetched_at}`}
          isLoading={list.isLoading}
          error={list.error}
          hasMore={list.hasNextPage}
          onMore={() => list.fetchNextPage()}
          loadingMore={list.isFetchingNextPage}
          onRowClick={setOpen}
          empty="No results match these filters."
          columns={[
            { header: "Host", cell: (r) => <Mono className="text-sm text-slate-900">{r.host}</Mono> },
            { header: "Outcome", cell: (r) => <StatusBadge status={r.outcome} /> },
            { header: "HTTP", align: "right", cell: (r) => r.status ?? "—" },
            { header: "IP", cell: (r) => <Mono className="text-slate-600">{r.ip ?? "—"}</Mono> },
            {
              header: "WordPress",
              cell: (r) =>
                r.wordpress && r.wordpress.verdict !== "no_evidence" ? (
                  <span className="flex items-center gap-2">
                    <StatusBadge status={r.wordpress.verdict} />
                    {r.wordpress.version && <span className="text-xs text-slate-500">{r.wordpress.version}</span>}
                  </span>
                ) : (
                  <span className="text-slate-400">—</span>
                ),
            },
            { header: "Total", align: "right", cell: (r) => ms(r.timing.total_ms) },
            { header: "Campaign", cell: (r) => <span className="text-xs text-slate-500">{name(r.campaign_id)}</span> },
            { header: "Fetched", cell: (r) => <span className="whitespace-nowrap text-slate-500">{ago(r.fetched_at)}</span> },
          ]}
        />
      </Card>
      <Drawer open={!!open} onClose={() => setOpen(null)} title={open?.host ?? ""}>
        {open && <ResultDetail r={open} campaignName={name(open.campaign_id)} />}
      </Drawer>
    </>
  );
}

export default function ResultsPage() {
  return (
    <Suspense>
      <ResultsInner />
    </Suspense>
  );
}

function ResultDetail({ r, campaignName }: { r: ScanResult; campaignName: string }) {
  const phases: [string, number | undefined][] = [
    ["DNS", r.timing.dns_ms],
    ["Connect", r.timing.connect_ms],
    ["TLS", r.timing.tls_ms],
    ["TTFB", r.timing.ttfb_ms],
  ];
  const max = Math.max(1, r.timing.total_ms ?? 0, ...phases.map(([, v]) => v ?? 0));
  return (
    <div className="space-y-6 text-sm">
      <KV
        rows={[
          ["Outcome", <StatusBadge key="o" status={r.outcome} />],
          ["HTTP status", r.status ?? "—"],
          [
            "Final URL",
            r.final_url ? (
              <Mono key="u" className="break-all">
                {r.final_url}
              </Mono>
            ) : (
              "—"
            ),
          ],
          ["IP", <Mono key="ip">{r.ip ?? "—"}</Mono>],
          [
            "Campaign",
            <Link key="c" href={`/campaigns/${r.campaign_id}`} className="text-indigo-600 hover:underline">
              {campaignName}
            </Link>,
          ],
          ["Fetched", dateTime(r.fetched_at)],
        ]}
      />

      <section>
        <h3 className="mb-2 font-semibold text-slate-800">Timing</h3>
        <ul className="space-y-1.5">
          {phases
            .filter(([, v]) => v !== undefined)
            .map(([k, v]) => (
              <li key={k} className="flex items-center gap-3">
                <span className="w-16 text-slate-500">{k}</span>
                <span className="relative h-4 flex-1">
                  <span className="absolute inset-y-0.5 left-0 rounded-r-[4px] bg-[#257de0]" style={{ width: `${Math.max(0.5, ((v ?? 0) / max) * 100)}%` }} />
                </span>
                <span className="w-20 text-right tabular-nums">{ms(v)}</span>
              </li>
            ))}
          <li className="flex items-center gap-3 border-t border-slate-100 pt-1.5 font-medium">
            <span className="w-16">Total</span>
            <span className="flex-1" />
            <span className="w-20 text-right tabular-nums">{ms(r.timing.total_ms)}</span>
          </li>
        </ul>
      </section>

      <section>
        <h3 className="mb-2 font-semibold text-slate-800">TLS certificate</h3>
        {!r.tls ? (
          <p className="text-slate-500">{r.final_url?.startsWith("http://") ? "Plain HTTP, no certificate." : "Not recorded."}</p>
        ) : (
          <KV
            rows={[
              [
                "Validity",
                r.tls.valid ? (
                  <Badge key="v" tone="green">
                    valid
                  </Badge>
                ) : (
                  <Badge key="v" tone="red">
                    {humanize(r.tls.problem ?? "invalid")}
                  </Badge>
                ),
              ],
              ["Version", r.tls.version ?? "—"],
              ["Subject", <Mono key="s">{r.tls.subject ?? "—"}</Mono>],
              ["Issuer", r.tls.issuer ?? "—"],
              ["Expires", dateTime(r.tls.not_after)],
              [
                "SANs",
                r.tls.sans.length ? (
                  <Mono key="sans" className="break-all">
                    {r.tls.sans.slice(0, 8).join(", ")}
                    {r.tls.sans.length > 8 ? ` +${r.tls.sans.length - 8}` : ""}
                  </Mono>
                ) : (
                  "—"
                ),
              ],
            ]}
          />
        )}
        <p className="mt-2 text-xs text-slate-500">Certificates aren’t verified while scanning, so sites with broken TLS are still fingerprinted.</p>
      </section>

      <section>
        <h3 className="mb-2 font-semibold text-slate-800">WordPress</h3>
        {!r.wordpress ? (
          <p className="text-slate-500">Not analysed (no HTTP response).</p>
        ) : (
          <KV
            rows={[
              ["Verdict", <StatusBadge key="v" status={r.wordpress.verdict} />],
              ["Version", r.wordpress.version ?? "—"],
              [
                "Evidence",
                r.wordpress.evidence?.length ? (
                  <ul key="e" className="list-inside list-disc">
                    {r.wordpress.evidence.map((e) => (
                      <li key={e}>{e}</li>
                    ))}
                  </ul>
                ) : (
                  "—"
                ),
              ],
              [
                "Components",
                r.wordpress.components?.length ? (
                  <span key="c" className="flex flex-wrap gap-1">
                    {r.wordpress.components.map((c) => (
                      <Badge key={c}>{c}</Badge>
                    ))}
                  </span>
                ) : (
                  "—"
                ),
              ],
            ]}
          />
        )}
      </section>

      <section>
        <h3 className="mb-2 font-semibold text-slate-800">Response headers</h3>
        {r.headers && Object.keys(r.headers).length ? (
          <table className="w-full text-xs">
            <tbody>
              {Object.entries(r.headers).map(([k, v]) => (
                <tr key={k} className="border-t border-slate-100">
                  <td className="py-1 pr-4 align-top font-mono text-slate-500">{k}</td>
                  <td className="break-all py-1 font-mono text-slate-900">{v}</td>
                </tr>
              ))}
            </tbody>
          </table>
        ) : (
          <p className="text-slate-500">None recorded.</p>
        )}
      </section>
    </div>
  );
}
