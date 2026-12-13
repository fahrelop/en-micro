import Link from "next/link";
import { Mark } from "./logo";

export function Footer() {
  return (
    <footer className="mt-16 border-t border-ink-100 dark:border-ink-900">
      <div className="mx-auto flex max-w-6xl flex-wrap items-center gap-x-6 gap-y-2 px-4 py-6 text-sm text-ink-500">
        <span className="inline-flex items-center gap-2">
          <Mark className="h-5 w-5" /> en-micro lens
        </span>
        <Link href="/docs" className="hover:text-ink-900 dark:hover:text-ink-100">Query syntax &amp; API</Link>
        <Link href="/scanner" className="hover:text-ink-900 dark:hover:text-ink-100">About our scanner &amp; opt-out</Link>
        <Link href="/privacy" className="hover:text-ink-900 dark:hover:text-ink-100">Privacy</Link>
        <Link href="/terms" className="hover:text-ink-900 dark:hover:text-ink-100">Terms</Link>
        <span className="ml-auto">Data is collected from public homepages only.</span>
      </div>
    </footer>
  );
}
