"use client";
import Link from "next/link";
import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { Logo, Mark } from "./logo";
import { cx } from "./ui";
import { useMe } from "@/lib/api/hooks";

export function ThemeToggle() {
  const [dark, setDark] = useState<boolean | null>(null);
  useEffect(() => setDark(document.documentElement.classList.contains("dark")), []);
  const toggle = () => {
    const next = !document.documentElement.classList.contains("dark");
    document.documentElement.classList.toggle("dark", next);
    try {
      localStorage.setItem("lens-theme", next ? "dark" : "light");
    } catch {
      /* private mode */
    }
    setDark(next);
  };
  return (
    <button
      type="button"
      onClick={toggle}
      aria-label={dark ? "Switch to light theme" : "Switch to dark theme"}
      title={dark ? "Light theme" : "Dark theme"}
      className="rounded-lg p-2 text-ink-500 hover:bg-ink-100 hover:text-ink-900 dark:text-ink-400 dark:hover:bg-ink-800 dark:hover:text-ink-100"
    >
      {dark === false ? (
        <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden>
          <path d="M20 14.5A8 8 0 0 1 9.5 4a8 8 0 1 0 10.5 10.5z" strokeLinejoin="round" />
        </svg>
      ) : (
        <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="1.8" aria-hidden>
          <circle cx="12" cy="12" r="4" />
          <path d="M12 2v2M12 20v2M2 12h2M20 12h2M4.9 4.9l1.4 1.4M17.7 17.7l1.4 1.4M4.9 19.1l1.4-1.4M17.7 6.3l1.4-1.4" strokeLinecap="round" />
        </svg>
      )}
    </button>
  );
}

const NAV = [
  { href: "/search", label: "Search" },
  { href: "/docs", label: "Docs" },
  { href: "/scanner", label: "Scanner" },
];

export function Header() {
  const path = usePathname();
  const me = useMe();
  return (
    <header className="sticky top-0 z-20 border-b border-ink-100 bg-white/80 backdrop-blur dark:border-ink-900 dark:bg-ink-950/80">
      <div className="mx-auto flex h-14 max-w-6xl items-center gap-2 px-3 sm:gap-6 sm:px-4">
        <Link href="/" aria-label="en-micro lens home" className="shrink-0">
          <span className="sm:hidden">
            <Mark />
          </span>
          <span className="hidden sm:inline">
            <Logo />
          </span>
        </Link>
        <nav className="flex min-w-0 items-center gap-0.5 overflow-x-auto sm:gap-1">
          {NAV.map((n) => (
            <Link
              key={n.href}
              href={n.href}
              className={cx(
                "rounded-lg px-2 py-1.5 text-sm sm:px-3",
                path.startsWith(n.href) ? "bg-ink-100 font-medium text-ink-900 dark:bg-ink-800 dark:text-ink-50" : "text-ink-600 hover:text-ink-900 dark:text-ink-400 dark:hover:text-ink-100",
              )}
            >
              {n.label}
            </Link>
          ))}
        </nav>
        <div className="ml-auto flex shrink-0 items-center gap-1">
          <ThemeToggle />
          {me.data?.user ? (
            <Link href="/account" className="rounded-lg px-3 py-1.5 text-sm text-ink-700 hover:bg-ink-100 dark:text-ink-200 dark:hover:bg-ink-800" title={me.data.user.email}>
              Account
            </Link>
          ) : (
            <>
              <Link href="/login" className="hidden rounded-lg px-3 py-1.5 text-sm sm:inline text-ink-600 hover:text-ink-900 dark:text-ink-300 dark:hover:text-ink-50">
                Log in
              </Link>
              <Link href="/signup" className="whitespace-nowrap rounded-lg bg-beam-600 px-2.5 py-1.5 text-sm font-medium text-white hover:bg-beam-700 sm:px-3 dark:bg-beam-400 dark:text-ink-950 dark:hover:bg-beam-300">
                <span className="sm:hidden">Sign up</span>
                <span className="hidden sm:inline">Sign up free</span>
              </Link>
            </>
          )}
        </div>
      </div>
    </header>
  );
}
