"use client";
import { clsx } from "clsx";
import type { ButtonHTMLAttributes, InputHTMLAttributes, ReactNode } from "react";
import { ApiError, errorMessage } from "@/lib/api/client";

export const cx = clsx;

export function Button({ variant = "secondary", busy, className, children, ...p }: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: "primary" | "secondary" | "ghost"; busy?: boolean }) {
  return (
    <button
      {...p}
      disabled={p.disabled || busy}
      className={cx(
        "inline-flex items-center justify-center gap-2 rounded-lg px-3.5 py-2 text-sm font-medium transition focus:outline-none focus-visible:ring-2 focus-visible:ring-beam-500 disabled:cursor-not-allowed disabled:opacity-50",
        variant === "primary" && "bg-beam-600 text-white hover:bg-beam-700 dark:bg-beam-400 dark:text-ink-950 dark:hover:bg-beam-300",
        variant === "secondary" && "border border-ink-200 bg-white text-ink-800 hover:bg-ink-50 dark:border-ink-800 dark:bg-ink-900 dark:text-ink-100 dark:hover:bg-ink-800",
        variant === "ghost" && "text-ink-600 hover:bg-ink-100 dark:text-ink-300 dark:hover:bg-ink-800",
        className,
      )}
    >
      {busy && <Spinner />}
      {children}
    </button>
  );
}

export function Input({ className, ...p }: InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      {...p}
      className={cx(
        "block w-full rounded-lg border border-ink-200 bg-white px-3 py-2 text-sm text-ink-900 placeholder:text-ink-400 focus:border-beam-500 focus:outline-none focus:ring-1 focus:ring-beam-500 dark:border-ink-800 dark:bg-ink-900 dark:text-ink-100",
        className,
      )}
    />
  );
}

export function Card({ title, actions, children, className }: { title?: ReactNode; actions?: ReactNode; children: ReactNode; className?: string }) {
  return (
    <section className={cx("rounded-xl border border-ink-200 bg-white dark:border-ink-800 dark:bg-ink-900/60", className)}>
      {(title || actions) && (
        <header className="flex items-center justify-between gap-3 border-b border-ink-100 px-4 py-3 dark:border-ink-800">
          <h2 className="text-sm font-semibold">{title}</h2>
          {actions}
        </header>
      )}
      <div className="p-4">{children}</div>
    </section>
  );
}

export function Badge({ children, tone = "neutral", className, title }: { children: ReactNode; tone?: "neutral" | "beam" | "amber" | "green" | "red" | "violet"; className?: string; title?: string }) {
  return (
    <span
      title={title}
      className={cx(
        "inline-flex items-center gap-1 rounded-md px-1.5 py-0.5 text-xs font-medium ring-1 ring-inset",
        tone === "neutral" && "bg-ink-50 text-ink-700 ring-ink-200 dark:bg-ink-800/60 dark:text-ink-200 dark:ring-ink-700",
        tone === "beam" && "bg-beam-300/15 text-beam-700 ring-beam-500/30 dark:text-beam-300",
        tone === "amber" && "bg-amber-400/10 text-amber-700 ring-amber-500/30 dark:text-amber-300",
        tone === "green" && "bg-emerald-400/10 text-emerald-700 ring-emerald-500/30 dark:text-emerald-300",
        tone === "red" && "bg-red-400/10 text-red-700 ring-red-500/30 dark:text-red-300",
        tone === "violet" && "bg-violet-400/10 text-violet-700 ring-violet-500/30 dark:text-violet-300",
        className,
      )}
    >
      {children}
    </span>
  );
}

export function Spinner({ className }: { className?: string }) {
  return <span aria-hidden className={cx("inline-block h-4 w-4 animate-spin rounded-full border-2 border-current border-r-transparent", className)} />;
}

export function ErrorNote({ error, children }: { error: unknown; children?: ReactNode }) {
  if (!error) return null;
  return (
    <div role="alert" className="rounded-lg border border-red-500/30 bg-red-500/5 px-3 py-2 text-sm text-red-700 dark:text-red-300">
      {errorMessage(error)}
      {children}
    </div>
  );
}

export function isCode(err: unknown, ...codes: string[]) {
  return err instanceof ApiError && codes.includes(err.code);
}

export function Field({ label, hint, children }: { label: string; hint?: ReactNode; children: (id: string) => ReactNode }) {
  const id = `f-${label.toLowerCase().replace(/[^a-z0-9]+/g, "-")}`;
  return (
    <div className="space-y-1.5">
      <label htmlFor={id} className="block text-sm font-medium text-ink-700 dark:text-ink-200">
        {label}
      </label>
      {children(id)}
      {hint && <p className="text-xs text-ink-500">{hint}</p>}
    </div>
  );
}
