"use client";
import { useEffect, useState } from "react";
import { Code, QueryChip } from "@/components/query-bar";
import { Card } from "@/components/ui";
import { useFields } from "@/lib/api/hooks";
import { fmt } from "@/lib/format";

const OPS: [string, string][] = [
  ['app="joomla"', "= contains or matches (case-insensitive)"],
  ['host=="shop.example.com"', "== exact match, where a field supports it"],
  ['server!="nginx"', "!= is not (a site with no Server header counts as not nginx)"],
  ['app="joomla" && domain="ac.id"', "&& both conditions"],
  ['app="drupal" || app="joomla"', "|| either condition"],
  ['(app="drupal" || app="joomla") && status_code="200"', "parentheses group conditions"],
  ['"shop"', "a bare quoted value searches host names"],
];

export default function Docs() {
  const f = useFields();
  // Set after hydration: the page is prerendered, so reading window during render would mismatch.
  const [origin, setOrigin] = useState("https://en-micro.online");
  useEffect(() => setOrigin(window.location.origin), []);
  return (
    <main className="mx-auto max-w-4xl space-y-8 px-4 py-8">
      <header>
        <h1 className="text-2xl font-semibold">Query syntax &amp; API</h1>
        <p className="mt-1 text-ink-600 dark:text-ink-300">Every query is a list of <span className="font-mono">field=&quot;value&quot;</span> conditions. Values are always in double quotes; write <span className="font-mono">\&quot;</span> for a quote inside one.</p>
      </header>
      <Card title="Operators">
        <ul className="space-y-2">
          {OPS.map(([q, d]) => (
            <li key={q} className="grid gap-1 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] sm:gap-4">
              <code className="font-mono text-sm"><Code q={q} /></code>
              <span className="text-sm text-ink-600 dark:text-ink-300">{d}</span>
            </li>
          ))}
        </ul>
      </Card>
      <Card title="Fields">
        <table className="w-full text-sm">
          <thead>
            <tr className="text-left text-xs uppercase tracking-wide text-ink-500">
              <th className="pb-2 pr-4 font-medium">Field</th>
              <th className="pb-2 pr-4 font-medium">Meaning and example</th>
              <th className="pb-2 font-medium">==</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-ink-100 dark:divide-ink-800">
            {f.data?.fields.map((x) => (
              <tr key={x.name}>
                <td className="py-1.5 pr-4 align-top font-mono q-field">{x.name}</td>
                <td className="py-1.5 pr-4 text-ink-700 dark:text-ink-200">{x.help}</td>
                <td className="py-1.5 align-top text-ink-500">{x.exact ? "yes" : "—"}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </Card>
      <Card title="Technologies you can search">
        <div className="flex flex-wrap gap-2">
          {f.data?.techs.map((t) => (
            <QueryChip key={t.slug} q={`app="${t.slug}"`} label={t.name} />
          ))}
        </div>
      </Card>
      <Card title="API">
        <p className="text-sm text-ink-700 dark:text-ink-200">
          Create a free account, then make a key on the account page. Send it as a bearer token. Responses are JSON; the same query language applies.
        </p>
        <pre className="mt-3 overflow-x-auto rounded-lg bg-ink-50 p-3 font-mono text-xs dark:bg-ink-950">{`curl -H "Authorization: Bearer $LENS_KEY" \\
  '${origin}/api/lens/v1/search?size=100&page=1&q=${encodeURIComponent('app="joomla" && domain="ac.id"')}'

curl -H "Authorization: Bearer $LENS_KEY" '${origin}/api/lens/v1/host/example.com'
curl -H "Authorization: Bearer $LENS_KEY" '${origin}/api/lens/v1/stats?q=${encodeURIComponent('app="wordpress"')}'`}</pre>
        <p className="mt-3 text-sm text-ink-600 dark:text-ink-300">
          Search returns <span className="font-mono">total</span>, <span className="font-mono">total_capped</span> (more than {fmt(f.data?.limits.count_cap ?? 10000)} matches) and <span className="font-mono">items</span>. Errors are <span className="font-mono">{`{"error":{"code","message","pos"}}`}</span>; <span className="font-mono">pos</span> points at the problem in your query.
        </p>
      </Card>
      {f.data && (
        <Card title="Limits">
          <table className="w-full text-sm">
            <thead>
              <tr className="text-left text-xs uppercase tracking-wide text-ink-500">
                <th className="pb-2 font-medium">Plan</th>
                <th className="pb-2 font-medium">Per page</th>
                <th className="pb-2 font-medium">Deepest result</th>
                <th className="pb-2 font-medium">Results per day</th>
                <th className="pb-2 font-medium">Requests per hour</th>
              </tr>
            </thead>
            <tbody className="font-mono">
              {[f.data.limits.anonymous, f.data.limits.free].map((p) => (
                <tr key={p.plan}>
                  <td className="py-1 font-sans">{p.plan === "anonymous" ? "Without account" : "Free account"}</td>
                  <td>{p.max_page_size}</td>
                  <td>{fmt(p.max_results)}</td>
                  <td>{p.daily_results ? fmt(p.daily_results) : "—"}</td>
                  <td>{p.hourly_requests}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p className="mt-2 text-xs text-ink-500">Very broad queries stop after 5 seconds; add a filter such as app=, domain= or status_code=.</p>
        </Card>
      )}
    </main>
  );
}
