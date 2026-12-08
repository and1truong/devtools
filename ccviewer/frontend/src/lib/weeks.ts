// ISO weeks (Monday first) of the machine's local time zone, the zone the dates
// of the rows are shown in. Spec 01 §7.8 says UTC; east of Greenwich that put the
// work of a Monday morning into the week before.
//
// A day is a Date at some time of that local day. The counting of days and weeks
// is done on the calendar date written as UTC, where every day has 24 hours.

export interface Week {
  /** The ISO week-numbering year, which can differ from the calendar year. */
  year: number;
  week: number;
}

export const MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"] as const;

const DAY = 24 * 60 * 60 * 1000;

// A calendar date for counting. Date.UTC reads years 0-99 as 1900-1999;
// setUTCFullYear does not.
function calendar(year: number, month: number, day: number): Date {
  const date = new Date(0);
  date.setUTCFullYear(year, month, day);
  return date;
}

// The local time of a calendar date. A midnight that daylight saving skips
// becomes the hour after it, on the same day.
function local(year: number, month: number, day: number, hour = 0): Date {
  const date = new Date(0);
  date.setFullYear(year, month, day);
  date.setHours(hour, 0, 0, 0);
  return date;
}

// 0 for Monday to 6 for Sunday, of a calendar date.
function mondayIndex(date: Date): number {
  return (date.getUTCDay() + 6) % 7;
}

/** The week that holds the local day of the date. */
export function isoWeek(date: Date): Week {
  const day = calendar(date.getFullYear(), date.getMonth(), date.getDate());
  // The Thursday of a week lies in the week's year.
  day.setUTCDate(day.getUTCDate() + 3 - mondayIndex(day));
  const year = day.getUTCFullYear();
  const week = 1 + Math.floor((day.getTime() - calendar(year, 0, 1).getTime()) / (7 * DAY));
  return { year, week };
}

/** A day of the week, 0 for its Monday, at the local hour given. */
export function weekDay({ year, week }: Week, index: number, hour = 12): Date {
  // January 4th is always in week 1.
  const jan4 = calendar(year, 0, 4);
  const monday = new Date(jan4.getTime() + ((week - 1) * 7 - mondayIndex(jan4)) * DAY);
  return local(monday.getUTCFullYear(), monday.getUTCMonth(), monday.getUTCDate() + index, hour);
}

/** The start of the Monday of the week, local time. */
export function weekStart(week: Week): Date {
  return weekDay(week, 0, 0);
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
  const label = (d: Date) => `${MONTHS[d.getMonth()]} ${d.getDate()}`;
  return `${label(weekDay(week, 0))}–${label(weekDay(week, 6))}`;
}

// ---- Days and months, for the week picker (spec 02 section 8.3) ----

/** "YYYY-MM-DD" of the local day of the date, which sorts as the days do. */
export function dayKey(date: Date): string {
  const two = (n: number) => String(n).padStart(2, "0");
  return `${String(date.getFullYear()).padStart(4, "0")}-${two(date.getMonth() + 1)}-${two(date.getDate())}`;
}

export interface Month {
  year: number;
  /** 0 for January. */
  month: number;
}

/** The month so many months away. */
export function shiftMonth({ year, month }: Month, delta: number): Month {
  const date = calendar(year, month + delta, 1);
  return { year: date.getUTCFullYear(), month: date.getUTCMonth() };
}

/** Six rows of seven days, Monday first, around the month; each day at noon. */
export function monthGrid({ year, month }: Month): Date[][] {
  const first = 1 - mondayIndex(calendar(year, month, 1));
  return Array.from({ length: 6 }, (_, row) =>
    Array.from({ length: 7 }, (_, column) => local(year, month, first + row * 7 + column, 12)),
  );
}

/** "March 2026", in en-US whatever the locale (spec 01 §7.8). */
export function monthTitle({ year, month }: Month): string {
  return calendar(year, month, 1).toLocaleDateString("en-US", { month: "long", year: "numeric", timeZone: "UTC" });
}
