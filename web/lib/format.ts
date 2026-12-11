// Display formatters. All take null/undefined and return "—".
const DASH = "—";
type N = number | null | undefined;

export function num(n: N): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return DASH;
  return Math.round(n).toLocaleString("en-US");
}

/** 18400231 -> "18.4M" */
export function compact(n: N): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return DASH;
  const a = Math.abs(n);
  const units: [number, string][] = [[1e12, "T"], [1e9, "B"], [1e6, "M"], [1e3, "k"]];
  for (const [v, s] of units) {
    if (a >= v) {
      const x = n / v;
      return `${x.toFixed(Math.abs(x) < 100 ? 1 : 0).replace(/\.0$/, "")}${s}`;
    }
  }
  return String(Math.round(n));
}

export function rate(n: N, digits = 1): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return DASH;
  return n.toLocaleString("en-US", { minimumFractionDigits: digits, maximumFractionDigits: digits });
}

export function bytes(n: N): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return DASH;
  const u = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let x = n;
  while (x >= 1024 && i < u.length - 1) {
    x /= 1024;
    i++;
  }
  return `${i === 0 ? x : x.toFixed(x < 10 ? 1 : 0)} ${u[i]}`;
}

export function usd(n: N, digits?: number): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return DASH;
  const d = digits ?? (Math.abs(n) < 1 ? 3 : 2);
  return `$${n.toLocaleString("en-US", { minimumFractionDigits: d, maximumFractionDigits: d })}`;
}

export function pct(part: N, whole: N, digits = 1): string {
  if (part == null || !whole) return DASH;
  return `${((part / whole) * 100).toFixed(digits)}%`;
}

/** 11520 -> "3h 12m" */
export function duration(seconds: N): string {
  if (seconds === null || seconds === undefined || !Number.isFinite(seconds) || seconds < 0) return DASH;
  const s = Math.round(seconds);
  if (s < 60) return `${s}s`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m}m ${s % 60}s`;
  const h = Math.floor(m / 60);
  if (h < 48) return `${h}h ${m % 60}m`;
  return `${Math.floor(h / 24)}d ${h % 24}h`;
}

/** "3 min ago" relative to now. */
export function ago(iso: string | null | undefined, now = Date.now()): string {
  if (!iso) return DASH;
  const t = Date.parse(iso);
  if (Number.isNaN(t)) return DASH;
  const s = Math.round((now - t) / 1000);
  if (s < 0) return "just now";
  if (s < 10) return "just now";
  if (s < 60) return `${s}s ago`;
  const m = Math.floor(s / 60);
  if (m < 60) return `${m} min ago`;
  const h = Math.floor(m / 60);
  if (h < 48) return `${h} h ago`;
  return `${Math.floor(h / 24)} d ago`;
}

export function dateTime(iso: string | null | undefined): string {
  if (!iso) return DASH;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return DASH;
  return d.toISOString().replace("T", " ").replace(/:\d{2}(\.\d+)?Z$/, " UTC");
}

export function ms(n: N): string {
  if (n === null || n === undefined || !Number.isFinite(n)) return DASH;
  return n >= 1000 ? `${(n / 1000).toFixed(2)} s` : `${Math.round(n)} ms`;
}

export const humanize = (s: string) => s.replace(/_/g, " ");
