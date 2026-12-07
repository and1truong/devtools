// The display formats of spec 01 §7.8.

import { MONTHS } from "./weeks.ts";

/** "$1.23". "≥" marks a total that lacks the price of some model (G2). */
export function money(usd: number, unknownPrice = false): string {
  return `${unknownPrice ? "≥" : ""}$${usd.toFixed(2)}`;
}

/** Whole dollars with thousands separators, "$1,234". */
export function wholeMoney(usd: number): string {
  return `$${Math.round(usd).toLocaleString("en-US")}`;
}

/** "950", "1.2k" or "3.45M". */
export function compact(n: number): string {
  if (Math.abs(n) < 1000) return String(n);
  const thousands = (n / 1000).toFixed(1);
  // 999,950 rounds to 1000.0 thousands, which reads as a million.
  if (Math.abs(Number(thousands)) < 1000) return `${thousands}k`;
  return `${(n / 1_000_000).toFixed(2)}M`;
}

/** A plain number, as the locale writes it. */
export function count(n: number, locale?: string): string {
  return n.toLocaleString(locale);
}

/** The time of day, "hh:mm:ss" as the locale writes it. */
export function clockTime(ms: number, locale?: string): string {
  return new Date(ms).toLocaleTimeString(locale, { hour: "2-digit", minute: "2-digit", second: "2-digit" });
}

const two = (n: number) => String(n).padStart(2, "0");

/** "Mon d, hh:mm" in local time, like "Mar 3, 14:05". */
export function shortDateTime(ms: number): string {
  const d = new Date(ms);
  return `${MONTHS[d.getMonth()]} ${d.getDate()}, ${two(d.getHours())}:${two(d.getMinutes())}`;
}

/** "Ns", "Nm Ss" or "Nh Mm". */
export function duration(ms: number): string {
  const seconds = Math.max(0, Math.round(ms / 1000));
  if (seconds < 60) return `${seconds}s`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ${seconds % 60}s`;
  return `${Math.floor(seconds / 3600)}h ${Math.floor((seconds % 3600) / 60)}m`;
}

/** "just now", "N min ago", "N h ago", "yesterday" or "N days ago". */
export function relativeTime(ms: number, now: number = Date.now()): string {
  const seconds = Math.floor((now - ms) / 1000);
  if (seconds < 60) return "just now";
  if (seconds < 3600) return `${Math.floor(seconds / 60)} min ago`;
  if (seconds < 86400) return `${Math.floor(seconds / 3600)} h ago`;
  // Past a day, count the local calendar days. Rounding absorbs the hour a
  // day gains or loses to daylight saving.
  const midnight = (t: number) => new Date(t).setHours(0, 0, 0, 0);
  const days = Math.round((midnight(now) - midnight(ms)) / 86_400_000);
  return days <= 1 ? "yesterday" : `${days} days ago`;
}

/** A directory under /Users/<name> with that part written "~". */
export function tildePath(path: string): string {
  return path.replace(/^\/Users\/[^/]+(?=\/|$)/, "~");
}
