// ISO weeks (Monday first), computed in UTC (spec 01 §7.8).

export interface Week {
  /** The ISO week-numbering year, which can differ from the calendar year. */
  year: number;
  week: number;
}

export const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"] as const;

const DAY = 24 * 60 * 60 * 1000;

// Date.UTC reads years 0-99 as 1900-1999; setUTCFullYear does not.
function utcDate(year: number, month: number, day: number): Date {
  const date = new Date(0);
  date.setUTCFullYear(year, month, day);
  return date;
}

// 0 for Monday to 6 for Sunday.
function mondayIndex(date: Date): number {
  return (date.getUTCDay() + 6) % 7;
}

/** The week that holds the UTC day of the date. */
export function isoWeek(date: Date): Week {
  const day = utcDate(date.getUTCFullYear(), date.getUTCMonth(), date.getUTCDate());
  // The Thursday of a week lies in the week's year.
  day.setUTCDate(day.getUTCDate() + 3 - mondayIndex(day));
  const year = day.getUTCFullYear();
  const week = 1 + Math.floor((day.getTime() - utcDate(year, 0, 1).getTime()) / (7 * DAY));
  return { year, week };
}

/** The Monday of the week, at 00:00 UTC. */
export function weekStart({ year, week }: Week): Date {
  // January 4th is always in week 1.
  const jan4 = utcDate(year, 0, 4);
  return new Date(jan4.getTime() + ((week - 1) * 7 - mondayIndex(jan4)) * DAY);
}

/** "YYYY-Www", as in the URL of the session list. */
export function weekKey({ year, week }: Week): string {
  return `${String(year).padStart(4, "0")}-W${String(week).padStart(2, "0")}`;
}

/** Returns null for anything that is not an existing week written that way. */
export function parseWeekKey(key: string): Week | null {
  const match = /^(\d{4})-W(\d{2})$/.exec(key);
  if (!match) return null;
  const week = { year: Number(match[1]), week: Number(match[2]) };
  // Week 0, or week 53 of a 52 week year, lands in another week.
  return weekKey(isoWeek(weekStart(week))) === key ? week : null;
}

/** The days of the week, like "Mar 3–Mar 9". */
export function weekRange(week: Week): string {
  const monday = weekStart(week);
  const sunday = new Date(monday.getTime() + 6 * DAY);
  const label = (d: Date) => `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}`;
  return `${label(monday)}–${label(sunday)}`;
}

// ---- Days and months, for the week picker (spec 02 section 8.3) ----

/** "YYYY-MM-DD" of the UTC day of the date, which sorts as the days do. */
export function dayKey(date: Date): string {
  return date.toISOString().slice(0, 10);
}

export interface Month {
  year: number;
  /** 0 for January. */
  month: number;
}

/** The month so many months away. */
export function shiftMonth({ year, month }: Month, delta: number): Month {
  const date = utcDate(year, month + delta, 1);
  return { year: date.getUTCFullYear(), month: date.getUTCMonth() };
}

/** Six rows of seven days, Monday first, around the month. */
export function monthGrid({ year, month }: Month): Date[][] {
  const first = utcDate(year, month, 1);
  const start = first.getTime() - mondayIndex(first) * DAY;
  return Array.from({ length: 6 }, (_, row) => Array.from({ length: 7 }, (_, column) => new Date(start + (row * 7 + column) * DAY)));
}

/** "March 2026", in en-US whatever the locale (spec 01 §7.8). */
export function monthTitle({ year, month }: Month): string {
  return utcDate(year, month, 1).toLocaleDateString("en-US", { month: "long", year: "numeric", timeZone: "UTC" });
}
