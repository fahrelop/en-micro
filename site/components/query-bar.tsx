"use client";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useRef, useState } from "react";
import { tokenize } from "@/lib/query/highlight";
import { useFields } from "@/lib/api/hooks";
import { cx } from "./ui";

/**
 * Monospace query input with live syntax colors: a transparent <input> over a
 * highlighted copy of its text. errorPos (from the API) underlines the token
 * the server rejected.
 */
export function QueryBar({ initial = "", errorPos, large, autoFocus }: { initial?: string; errorPos?: number; large?: boolean; autoFocus?: boolean }) {
  const router = useRouter();
  const [q, setQ] = useState(initial);
  const [scroll, setScroll] = useState(0);
  const input = useRef<HTMLInputElement>(null);
  const fields = useFields();
  const known = useMemo(() => new Set(fields.data?.fields.map((f) => f.name) ?? []), [fields.data]);
  useEffect(() => setQ(initial), [initial]);
  const tokens = tokenize(q, known);
  const showErr = errorPos !== undefined && q === initial;

  const submit = () => {
    const t = q.trim();
    if (t) router.push(`/search?q=${encodeURIComponent(t)}`);
  };

  return (
    <form
      role="search"
      onSubmit={(e) => {
        e.preventDefault();
        submit();
      }}
      className={cx(
        "group flex items-center gap-2 rounded-xl border bg-white shadow-sm transition focus-within:border-beam-500 focus-within:ring-2 focus-within:ring-beam-500/30 dark:bg-ink-900",
        showErr ? "border-red-400 dark:border-red-500/60" : "border-ink-200 dark:border-ink-700",
        large ? "p-2 pl-4" : "p-1.5 pl-3",
      )}
    >
      <svg viewBox="0 0 24 24" className="h-5 w-5 shrink-0 text-ink-400" fill="none" stroke="currentColor" strokeWidth="2" aria-hidden>
        <circle cx="11" cy="11" r="7" />
        <path d="m20 20-3.5-3.5" strokeLinecap="round" />
      </svg>
      <div className={cx("relative min-w-0 flex-1 font-mono", large ? "text-base sm:text-lg" : "text-sm")}>
        <div aria-hidden className="pointer-events-none absolute inset-0 overflow-hidden whitespace-pre py-2">
          <div style={{ transform: `translateX(${-scroll}px)` }}>
            {tokens.map((t, i) => {
              const bad = showErr && errorPos! >= t.start && errorPos! < t.start + Math.max(1, t.text.length) && t.kind !== "space";
              return (
                <span key={i} className={cx(`q-${t.kind}`, bad && "q-error")}>
                  {t.text}
                </span>
              );
            })}
            {showErr && errorPos! >= q.length && <span className="q-error">{" "}</span>}
          </div>
        </div>
        <input
          ref={input}
          aria-label="Search query"
          name="q"
          value={q}
          autoFocus={autoFocus}
          spellCheck={false}
          autoComplete="off"
          autoCapitalize="off"
          placeholder='app="joomla" && domain="ac.id"'
          onChange={(e) => {
            setQ(e.target.value);
            setScroll(e.target.scrollLeft);
          }}
          onScroll={(e) => setScroll(e.currentTarget.scrollLeft)}
          onKeyUp={(e) => setScroll(e.currentTarget.scrollLeft)}
          onClick={(e) => setScroll(e.currentTarget.scrollLeft)}
          className="relative block w-full bg-transparent py-2 text-transparent caret-beam-600 outline-none placeholder:text-ink-400 dark:caret-beam-300"
        />
      </div>
      <button
        type="submit"
        className={cx(
          "shrink-0 rounded-lg bg-beam-600 font-medium text-white hover:bg-beam-700 dark:bg-beam-400 dark:text-ink-950 dark:hover:bg-beam-300",
          large ? "px-5 py-2.5" : "px-3.5 py-1.5 text-sm",
        )}
      >
        Search
      </button>
    </form>
  );
}

/** A clickable example query, colored like the query bar. */
export function QueryChip({ q, label }: { q: string; label?: string }) {
  const router = useRouter();
  return (
    <button
      type="button"
      onClick={() => router.push(`/search?q=${encodeURIComponent(q)}`)}
      className="rounded-lg border border-ink-200 bg-white px-2.5 py-1.5 text-left font-mono text-xs hover:border-beam-500 dark:border-ink-800 dark:bg-ink-900/60 dark:hover:border-beam-400"
      title={label}
    >
      <Code q={q} />
    </button>
  );
}

export function Code({ q }: { q: string }) {
  return (
    <>
      {tokenize(q).map((t, i) => (
        <span key={i} className={`q-${t.kind}`}>
          {t.text}
        </span>
      ))}
    </>
  );
}
