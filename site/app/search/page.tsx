"use client";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { AssetCard } from "@/components/asset";
import { QueryBar } from "@/components/query-bar";
import { useTechNames } from "@/components/tech-names";
import { Badge, Button, ErrorNote, Spinner, cx, isCode } from "@/components/ui";
import { ApiError } from "@/lib/api/client";
import { useMe, useSearch, useStats } from "@/lib/api/hooks";
import type { Facet } from "@/lib/api/schemas";
import { fmt } from "@/lib/format";
import { andCondition, quote } from "@/lib/query/highlight";

export default function SearchPage() {
  return (
    <Suspense fallback={null}>
      <Search />
    </Suspense>
  );
}

function Search() {
  const params = useSearchParams();
  const router = useRouter();
  const q = params.get("q") ?? "";
  const page = Math.max(1, Number(params.get("page")) || 1);
  const me = useMe();
  const size = me.data?.user ? 20 : 10;
  const res = useSearch(q, page, size);
  const stats = useStats(q);
  const errPos = res.error instanceof ApiError ? res.error.pos : undefined;
  const go = (nq: string, np = 1) => router.push(`/search?q=${encodeURIComponent(nq)}${np > 1 ? `&page=${np}` : ""}`);
  const lastPage = res.data ? Math.max(1, Math.ceil(Math.min(res.data.total, res.data.plan.max_results) / res.data.size)) : 1;

  return (
    <main className="mx-auto max-w-6xl px-4 py-6">
      <QueryBar initial={q} errorPos={errPos} />
      {!q && <p className="mt-8 text-center text-ink-500">Type a query, for example <code className="font-mono">app=&quot;joomla&quot;</code>. See the <Link href="/docs" className="text-beam-700 underline dark:text-beam-300">query syntax</Link>.</p>}
      {q && (
        <div className="mt-5 grid gap-6 lg:grid-cols-[1fr_260px]">
          <section aria-label="Results" className="min-w-0">
            <div className="mb-3 flex flex-wrap items-center gap-3 text-sm text-ink-500">
              {res.data && (
                <span>
                  <strong className="font-mono text-ink-900 dark:text-ink-50">{fmt(res.data.total)}{res.data.total_capped ? "+" : ""}</strong> results
                  <span className="ml-2 text-xs">({res.data.took_ms} ms)</span>
                </span>
              )}
              {res.isFetching && <Spinner className="text-beam-500" />}
              <ApiSnippet q={q} />
            </div>
            <SearchError error={res.error} signedIn={!!me.data?.user} />
            {res.data && res.data.items.length === 0 && !res.isFetching && (
              <div className="rounded-xl border border-dashed border-ink-200 p-10 text-center text-ink-500 dark:border-ink-800">
                No sites match. Try a broader condition, such as <code className="font-mono">domain=</code> instead of <code className="font-mono">host==</code>.
              </div>
            )}
            <div className={cx("space-y-3", res.isPlaceholderData && "opacity-60")}>
              {res.data?.items.map((a) => <AssetCard key={a.host} asset={a} />)}
            </div>
            {res.data && res.data.total > 0 && (
              <nav className="mt-5 flex items-center justify-between gap-3" aria-label="Pages">
                <Button disabled={page <= 1} onClick={() => go(q, page - 1)}>← Previous</Button>
                <span className="text-sm text-ink-500">
                  Page {page} of {fmt(lastPage)}
                  {!me.data?.user && res.data.total > res.data.size && (
                    <>
                      {" · "}
                      <Link href="/signup" className="text-beam-700 underline dark:text-beam-300">sign up free</Link> to see up to 1,000
                    </>
                  )}
                </span>
                <Button disabled={page >= lastPage} onClick={() => go(q, page + 1)}>Next →</Button>
              </nav>
            )}
          </section>
          <aside aria-label="Summary" className="space-y-5">
            {stats.data && (
              <>
                <Facets title="Technologies" items={stats.data.facets.techs} toCond={(v) => `app=${quote(v)}`} onPick={(c) => go(andCondition(q, c))} tech />
                <Facets title="Servers" items={stats.data.facets.servers} toCond={(v) => `server=${quote(v)}`} onPick={(c) => go(andCondition(q, c))} />
                <Facets title="Status codes" items={stats.data.facets.status_codes} toCond={(v) => `status_code=${quote(v)}`} onPick={(c) => go(andCondition(q, c))} />
                <p className="text-xs text-ink-500">Summary of the first {fmt(stats.data.facets.sampled)} matches.</p>
              </>
            )}
          </aside>
        </div>
      )}
    </main>
  );
}

function SearchError({ error, signedIn }: { error: unknown; signedIn: boolean }) {
  if (!error) return null;
  const upsell = !signedIn && isCode(error, "plan_limit", "rate_limited");
  return (
    <div className="mb-3">
      <ErrorNote error={error}>
        {upsell && (
          <div className="mt-2">
            <Link href="/signup" className="font-medium underline">Create a free account</Link> for 100 results per page and an API key.
          </div>
        )}
        {isCode(error, "bad_query") && (
          <div className="mt-1 text-xs">
            Check the <Link href="/docs" className="underline">query syntax</Link>. Values need double quotes: <code className="font-mono">app=&quot;joomla&quot;</code>.
          </div>
        )}
      </ErrorNote>
    </div>
  );
}

function Facets({ title, items, toCond, onPick, tech }: { title: string; items: Facet[]; toCond: (v: string) => string; onPick: (cond: string) => void; tech?: boolean }) {
  const names = useTechNames();
  if (items.length === 0) return null;
  const max = Math.max(...items.map((i) => i.count));
  return (
    <div>
      <h3 className="mb-2 text-xs font-semibold uppercase tracking-wide text-ink-500">{title}</h3>
      <ul className="space-y-1">
        {items.map((f) => (
          <li key={f.value}>
            <button
              type="button"
              onClick={() => onPick(toCond(f.value))}
              title={`Add ${toCond(f.value)}`}
              className="group relative flex w-full items-center justify-between overflow-hidden rounded-md px-2 py-1 text-left text-sm hover:bg-ink-100 dark:hover:bg-ink-800"
            >
              <span className="absolute inset-y-0 left-0 bg-beam-500/10" style={{ width: `${(f.count / max) * 100}%` }} aria-hidden />
              <span className="relative truncate group-hover:text-beam-700 dark:group-hover:text-beam-300">{tech ? names(f.value) : f.value || "—"}</span>
              <span className="relative ml-2 font-mono text-xs text-ink-500">{fmt(f.count)}</span>
            </button>
          </li>
        ))}
      </ul>
    </div>
  );
}

function ApiSnippet({ q }: { q: string }) {
  const [open, setOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const origin = typeof window === "undefined" ? "https://en-micro.online" : window.location.origin;
  const cmd = `curl -H "Authorization: Bearer $LENS_KEY" '${origin}/api/lens/v1/search?size=100&q=${encodeURIComponent(q)}'`;
  return (
    <div className="ml-auto">
      <button type="button" onClick={() => setOpen((o) => !o)} className="rounded-md px-2 py-1 text-xs text-ink-500 hover:bg-ink-100 dark:hover:bg-ink-800">
        {open ? "Hide API call" : "API call"}
      </button>
      {open && (
        <div className="absolute left-4 right-4 z-10 mt-2 max-w-3xl rounded-xl border border-ink-200 bg-white p-3 shadow-lg sm:left-auto sm:right-auto dark:border-ink-700 dark:bg-ink-900">
          <pre className="overflow-x-auto whitespace-pre-wrap break-all font-mono text-xs text-ink-700 dark:text-ink-200">{cmd}</pre>
          <div className="mt-2 flex items-center gap-2">
            <Button
              className="px-2 py-1 text-xs"
              onClick={() => {
                navigator.clipboard?.writeText(cmd);
                setCopied(true);
                setTimeout(() => setCopied(false), 1500);
              }}
            >
              {copied ? "Copied" : "Copy"}
            </Button>
            <span className="text-xs text-ink-500">
              Get your key on the <Link href="/account" className="underline">account page</Link>.
            </span>
            <Badge className="ml-auto">JSON</Badge>
          </div>
        </div>
      )}
    </div>
  );
}
