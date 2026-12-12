"use client";
import Link from "next/link";
import { Logo } from "@/components/logo";
import { QueryBar, QueryChip } from "@/components/query-bar";
import { useTechNames } from "@/components/tech-names";
import { useOverview } from "@/lib/api/hooks";
import { ago, fmt } from "@/lib/format";

const EXAMPLES = [
  { q: 'app="wordpress" && wp.plugin="woocommerce"', label: "WooCommerce shops" },
  { q: 'app="ojs" && domain="ac.id"', label: "University journals on Open Journal Systems" },
  { q: 'cms="joomla" && domain="go.id"', label: "Government sites on Joomla" },
  { q: 'app="moodle" && cert.valid="false"', label: "Moodle with certificate problems" },
  { q: 'app="wordpress" && version="5."', label: "WordPress 5.x, long out of date" },
  { q: 'server="nginx" && status_code="200"', label: "nginx answering 200" },
];

export default function Home() {
  const ov = useOverview();
  const names = useTechNames();
  const o = ov.data?.overview;
  return (
    <main>
      <section className="relative overflow-hidden">
        <div className="lens-grid absolute inset-0" aria-hidden />
        <div className="relative mx-auto max-w-3xl px-4 pb-14 pt-20 text-center sm:pt-28">
          <Logo large />
          <p className="mx-auto mt-4 max-w-xl text-balance text-ink-600 dark:text-ink-300">
            Search the web by the software it runs. Find every site on a CMS, a version, a domain, an IP range or a certificate.
          </p>
          <div className="mt-8 text-left">
            <QueryBar large autoFocus />
          </div>
          <div className="mt-4 flex flex-wrap justify-center gap-2">
            {EXAMPLES.map((e) => (
              <QueryChip key={e.q} q={e.q} label={e.label} />
            ))}
          </div>
          <dl className="mx-auto mt-10 grid max-w-xl grid-cols-3 gap-4 text-center">
            <Stat label="sites indexed" value={o ? fmt(o.assets) : "…"} />
            <Stat label="with a CMS identified" value={o ? fmt(o.with_cms) : "…"} />
            <Stat label="last update" value={o?.last_seen && !o.last_seen.startsWith("0001") ? ago(o.last_seen) : "…"} />
          </dl>
        </div>
      </section>
      {o && o.top_cms.length > 0 && (
        <section className="mx-auto max-w-6xl px-4">
          <h2 className="mb-3 text-sm font-semibold uppercase tracking-wide text-ink-500">Most common CMS in the index</h2>
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
            {o.top_cms.map((c) => (
              <Link
                key={c.value}
                href={`/search?q=${encodeURIComponent(`app="${c.value}"`)}`}
                className="group rounded-xl border border-ink-200 bg-white p-3 hover:border-beam-500 dark:border-ink-800 dark:bg-ink-900/60 dark:hover:border-beam-400"
              >
                <div className="font-medium group-hover:text-beam-700 dark:group-hover:text-beam-300">{names(c.value)}</div>
                <div className="font-mono text-sm text-ink-500">{fmt(c.count)}</div>
              </Link>
            ))}
          </div>
        </section>
      )}
    </main>
  );
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div>
      <dd className="font-mono text-2xl font-semibold text-ink-900 dark:text-ink-50">{value}</dd>
      <dt className="text-xs text-ink-500">{label}</dt>
    </div>
  );
}
