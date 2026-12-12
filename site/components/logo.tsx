import { clsx } from "clsx";

/** The en-micro lens mark: an aperture ring with a focus point. */
export function Mark({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 32 32" className={clsx("h-7 w-7", className)} fill="none" aria-hidden>
      <circle cx="16" cy="16" r="13" className="stroke-beam-600 dark:stroke-beam-400" strokeWidth="2.2" />
      <path d="M16 3v5M16 24v5M3 16h5M24 16h5" className="stroke-beam-600 dark:stroke-beam-400" strokeWidth="2.2" strokeLinecap="round" />
      <circle cx="16" cy="16" r="6.5" className="stroke-ink-400 dark:stroke-ink-500" strokeWidth="1.4" strokeDasharray="2.6 2.2" />
      <circle cx="18.2" cy="13.8" r="2.6" className="fill-amber-500 dark:fill-amber-300" />
    </svg>
  );
}

export function Logo({ large }: { large?: boolean }) {
  return (
    <span className={clsx("inline-flex items-center gap-2 font-semibold tracking-tight", large ? "text-3xl sm:text-4xl" : "text-lg")}>
      <Mark className={large ? "h-11 w-11 sm:h-12 sm:w-12" : undefined} />
      <span>
        en-micro<span className="font-mono font-medium text-beam-600 dark:text-beam-400"> lens</span>
      </span>
    </span>
  );
}
