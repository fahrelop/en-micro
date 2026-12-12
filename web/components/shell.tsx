"use client";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useQueryClient } from "@tanstack/react-query";
import { useEffect, useState, type ReactNode } from "react";
import { useHealth, useMe } from "@/lib/api/hooks";
import { logout } from "@/lib/api/endpoints";
import { ApiError } from "@/lib/api/client";
import { Badge, Spinner, cx } from "./ui";

export function Logo() {
  return (
    <span className="inline-flex items-center gap-2 font-semibold text-slate-900">
      <svg viewBox="0 0 24 24" className="h-6 w-6 text-indigo-600" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden>
        <circle cx="10.5" cy="10.5" r="6.5" />
        <path d="M15.5 15.5 21 21M7.5 10.5h6M10.5 7.5c1.2 1 1.8 2 1.8 3s-.6 2-1.8 3" />
      </svg>
      <span>
        <span className="font-normal text-slate-500">en-micro</span> Lens
      </span>
    </span>
  );
}

const NAV: { group: string; items: { href: string; label: string }[] }[] = [
  { group: "Overview", items: [{ href: "/", label: "Dashboard" }] },
  {
    group: "Scanning",
    items: [
      { href: "/datasets", label: "Datasets" },
      { href: "/campaigns", label: "Campaigns" },
      { href: "/results", label: "Results" },
    ],
  },
  {
    group: "Data",
    items: [
      { href: "/wordpress", label: "WordPress" },
      { href: "/exports", label: "Exports" },
    ],
  },
  {
    group: "Infrastructure",
    items: [
      { href: "/fleet", label: "Fleet" },
      { href: "/agents", label: "Agents" },
    ],
  },
  {
    group: "Admin",
    items: [
      { href: "/settings", label: "Settings & opt-out" },
      { href: "/audit", label: "Audit log" },
    ],
  },
];

function isActive(path: string, href: string) {
  return href === "/" ? path === "/" : path === href || path.startsWith(`${href}/`);
}

function HealthPill() {
  const { data, error } = useHealth();
  if (error) return <Badge tone="red" dot>API unreachable</Badge>;
  if (!data) return null;
  const ok = data.status === "ok" && data.db === "ok" && data.s3 === "ok";
  return (
    <span title={`db: ${data.db} · s3: ${data.s3} · version ${data.version}`}>
      <Badge tone={ok ? "green" : "amber"} dot>
        {ok ? "healthy" : `degraded (db ${data.db}, s3 ${data.s3})`}
      </Badge>
    </span>
  );
}

export function AppShell({ children }: { children: ReactNode }) {
  const path = usePathname();
  const router = useRouter();
  const qc = useQueryClient();
  const me = useMe();
  const [navOpen, setNavOpen] = useState(false);
  useEffect(() => setNavOpen(false), [path]);

  const unauth = me.error instanceof ApiError && me.error.status === 401;
  useEffect(() => {
    if (unauth) router.replace(`/login?next=${encodeURIComponent(path)}`);
  }, [unauth, path, router]);

  if (me.isLoading || unauth) {
    return (
      <div className="flex min-h-screen items-center justify-center gap-2 text-sm text-slate-500">
        <Spinner /> Loading…
      </div>
    );
  }

  const nav = (
    <nav className="space-y-5 px-3 py-4" aria-label="Main">
      {NAV.map((g) => (
        <div key={g.group}>
          <div className="mb-1 px-2 text-[11px] font-semibold uppercase tracking-wider text-slate-400">{g.group}</div>
          <ul className="space-y-0.5">
            {g.items.map((it) => (
              <li key={it.href}>
                <Link
                  href={it.href}
                  aria-current={isActive(path, it.href) ? "page" : undefined}
                  className={cx(
                    "block rounded-md px-2 py-1.5 text-sm",
                    isActive(path, it.href) ? "bg-indigo-50 font-medium text-indigo-700" : "text-slate-700 hover:bg-slate-100",
                  )}
                >
                  {it.label}
                </Link>
              </li>
            ))}
          </ul>
        </div>
      ))}
    </nav>
  );

  return (
    <div className="min-h-screen lg:pl-56">
      <aside className="fixed inset-y-0 left-0 hidden w-56 flex-col border-r border-slate-200 bg-white lg:flex">
        <div className="flex h-14 items-center border-b border-slate-100 px-5">
          <Logo />
        </div>
        <div className="flex-1 overflow-y-auto">{nav}</div>
      </aside>
      {navOpen && (
        <div className="fixed inset-0 z-40 lg:hidden">
          <div className="absolute inset-0 bg-slate-900/30" onClick={() => setNavOpen(false)} />
          <aside className="relative h-full w-64 overflow-y-auto bg-white shadow-xl">
            <div className="flex h-14 items-center border-b border-slate-100 px-5">
              <Logo />
            </div>
            {nav}
          </aside>
        </div>
      )}
      <header className="sticky top-0 z-30 flex h-14 items-center justify-between gap-3 border-b border-slate-200 bg-white/90 px-4 backdrop-blur lg:px-8">
        <button className="rounded p-1.5 text-slate-600 hover:bg-slate-100 lg:hidden" onClick={() => setNavOpen(true)} aria-label="Open navigation">
          ☰
        </button>
        <div className="flex items-center gap-2">
          <HealthPill />
          {process.env.NEXT_PUBLIC_EM_MOCK === "1" && (
            <span title="EM_API_URL is not set: the UI is talking to the built-in mock API">
              <Badge tone="indigo">mock data</Badge>
            </span>
          )}
        </div>
        <div className="flex items-center gap-3 text-sm text-slate-600">
          <span>{me.data?.user.username}</span>
          <button
            className="rounded-md px-2 py-1 text-slate-500 hover:bg-slate-100 hover:text-slate-900"
            onClick={async () => {
              await logout().catch(() => {});
              qc.clear();
              router.replace("/login");
            }}
          >
            Sign out
          </button>
        </div>
      </header>
      <main className="mx-auto max-w-7xl px-4 py-6 lg:px-8">{children}</main>
    </div>
  );
}
