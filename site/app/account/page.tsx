"use client";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { Button, Card, ErrorNote, Spinner } from "@/components/ui";
import { logout, rotateKey } from "@/lib/api/endpoints";
import { keys, useMe } from "@/lib/api/hooks";
import { ago, date, fmt } from "@/lib/format";

export default function Account() {
  const me = useMe();
  const router = useRouter();
  const qc = useQueryClient();
  const [newKey, setNewKey] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const rotate = useMutation({
    mutationFn: rotateKey,
    onSuccess: (r) => {
      setNewKey(r.api_key);
      qc.invalidateQueries({ queryKey: keys.me });
    },
  });
  const out = useMutation({
    mutationFn: logout,
    onSuccess: () => {
      qc.clear();
      router.push("/");
    },
  });
  useEffect(() => {
    if (me.data && !me.data.user) router.replace("/login?next=/account");
  }, [me.data, router]);
  const d = me.data;
  if (!d?.user) return <main className="mx-auto max-w-3xl px-4 py-16">{me.isLoading && <Spinner className="text-beam-500" />}</main>;
  const usage = d.usage ?? { queries: 0, results: 0 };
  const pct = d.plan.daily_results ? Math.min(100, (usage.results / d.plan.daily_results) * 100) : 0;
  return (
    <main className="mx-auto max-w-3xl space-y-6 px-4 py-8">
      <header className="flex flex-wrap items-center gap-3">
        <div>
          <h1 className="text-2xl font-semibold">Account</h1>
          <p className="text-sm text-ink-500">{d.user.email} · {d.plan.plan} plan · since {date(d.user.created_at)}</p>
          {d.login_methods && d.login_methods.length > 0 && (
            <p className="text-xs text-ink-500">
              Signs in with {d.login_methods.map((m) => ({ password: "password", google: "Google", github: "GitHub" })[m] ?? m).join(" and ")}
            </p>
          )}
        </div>
        <Button className="ml-auto" variant="ghost" busy={out.isPending} onClick={() => out.mutate()}>
          Log out
        </Button>
      </header>
      <Card title="Today's usage">
        <div className="flex items-baseline justify-between text-sm">
          <span>
            <strong className="font-mono text-lg">{fmt(usage.results)}</strong> of {fmt(d.plan.daily_results)} results
          </span>
          <span className="text-ink-500">{fmt(usage.queries)} searches · resets 00:00 UTC</span>
        </div>
        <div className="mt-2 h-2 overflow-hidden rounded-full bg-ink-100 dark:bg-ink-800">
          <div className="h-full rounded-full bg-beam-500" style={{ width: `${pct}%` }} />
        </div>
        <p className="mt-3 text-xs text-ink-500">
          Up to {d.plan.max_page_size} results per page, {fmt(d.plan.max_results)} per query, {d.plan.hourly_requests} requests per hour.
        </p>
      </Card>
      <Card title="API key">
        {newKey ? (
          <div className="space-y-2">
            <p className="text-sm font-medium text-amber-700 dark:text-amber-300">Copy your key now. It is shown only once.</p>
            <div className="flex items-center gap-2">
              <code data-testid="api-key" className="min-w-0 flex-1 break-all rounded-lg bg-ink-50 p-2 font-mono text-sm dark:bg-ink-950">{newKey}</code>
              <Button
                onClick={() => {
                  navigator.clipboard?.writeText(newKey);
                  setCopied(true);
                }}
              >
                {copied ? "Copied" : "Copy"}
              </Button>
            </div>
          </div>
        ) : d.api_key ? (
          <p className="text-sm">
            <span className="font-mono">{d.api_key.prefix}…</span> created {ago(d.api_key.created_at)}
            {d.api_key.last_used_at ? `, last used ${ago(d.api_key.last_used_at)}` : ", never used"}.
          </p>
        ) : (
          <p className="text-sm text-ink-500">You have no API key yet.</p>
        )}
        <div className="mt-3 flex items-center gap-3">
          <Button variant={d.api_key ? "secondary" : "primary"} busy={rotate.isPending} onClick={() => rotate.mutate()}>
            {d.api_key ? "Replace key" : "Create API key"}
          </Button>
          {d.api_key && <span className="text-xs text-ink-500">Replacing stops the old key at once.</span>}
          <Link href="/docs" className="ml-auto text-sm text-beam-700 underline dark:text-beam-300">How to use it</Link>
        </div>
        <ErrorNote error={rotate.error} />
      </Card>
      <p className="text-xs text-ink-500">Forgot your password later? Email the address on the <Link href="/scanner" className="underline">scanner page</Link> from this account&apos;s email.</p>
    </main>
  );
}
