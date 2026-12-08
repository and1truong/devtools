// What the session list shows (spec 02 section 8, gaps G4 and G7): the filters
// and their counts, search, the grouping by year and week, and what the rename
// prompts of the filter bar mean. Weeks are those of the last activity, in local
// time.

import type { Row } from "../mygo.ts";
import type { SessionsQuery } from "./router.ts";
import { dayKey, isoWeek, parseWeekKey, type Week, weekKey } from "./weeks.ts";

const DAY = 24 * 60 * 60 * 1000;

export const ALL_WEEKS = "all";

export interface Filters {
  /** "YYYY-Www" or ALL_WEEKS. */
  week: string;
  named: boolean;
  /** "" for all. */
  project: string;
  /** "" for all. */
  tag: string;
}

/** Equal for two names of one project or tag: case does not count. */
export const nameKey = (name: string): string => name.trim().toLowerCase();

const sameName = (a: string, b: string) => nameKey(a) === nameKey(b);

export const weekKeyAt = (ms: number): string => weekKey(isoWeek(new Date(ms)));

/** The filters of an address. Without a week it is the current one. */
export function filtersFromQuery(query: SessionsQuery, now: number): Filters {
  return {
    week: query.week ?? weekKeyAt(now),
    named: query.show === "named",
    project: query.project ?? "",
    tag: query.tag ?? "",
  };
}

/** The query of the filters; a default is not written (spec 02 section 8.6). */
export function queryFromFilters(filters: Filters, now: number): SessionsQuery {
  const query: SessionsQuery = {};
  if (filters.week !== weekKeyAt(now)) query.week = filters.week;
  if (filters.tag) query.tag = filters.tag;
  if (filters.project) query.project = filters.project;
  if (filters.named) query.show = "named";
  return query;
}

export function filterSessions(rows: readonly Row[], { week, named, project, tag }: Filters): Row[] {
  return rows.filter(
    (row) =>
      (week === ALL_WEEKS || weekKeyAt(row.lastActive) === week) &&
      (!named || row.name !== "") &&
      (!project || sameName(row.project, project)) &&
      (!tag || row.tags.some((t) => sameName(t, tag))),
  );
}

// Typed text and file names can differ in how they compose accented letters.
const folded = (text: string) => text.normalize("NFC").toLowerCase();

/** A case-insensitive substring of the name, title, cwd, id, project or a tag. */
export function searchSessions(rows: readonly Row[], text: string): Row[] {
  const wanted = folded(text);
  if (!wanted) return [...rows];
  return rows.filter((row) =>
    [row.name, row.title, row.cwd, row.id, row.project, ...row.tags].some((field) => folded(field).includes(wanted)),
  );
}

/**
 * What the list shows. A search looks in every week: the week filter is set
 * aside while there is a text, and the others still hold (spec 02 section 8).
 */
export function visibleSessions(rows: readonly Row[], filters: Filters, search: string): Row[] {
  return searchSessions(filterSessions(rows, search ? { ...filters, week: ALL_WEEKS } : filters), search);
}

// ---- The filter bar ----

export interface WeekOption {
  key: string;
  week: Week;
  /** All sessions of the week, whatever the other filters. */
  count: number;
  /** Chosen in the calendar and outside the usual list. */
  picked: boolean;
}

/**
 * The week rows below "All weeks": the current week, then the other weeks with
 * activity in the last 28 days, the newest first, then a picked one.
 */
export function weekOptions(rows: readonly Row[], selected: string, now: number): WeekOption[] {
  const counts = new Map<string, number>();
  const recent = new Set<string>();
  for (const row of rows) {
    const key = weekKeyAt(row.lastActive);
    counts.set(key, (counts.get(key) ?? 0) + 1);
    if (row.lastActive >= now - 28 * DAY) recent.add(key);
  }
  const current = weekKeyAt(now);
  recent.delete(current);
  // The keys sort as the weeks do.
  const keys = [current, ...[...recent].sort().reverse()];
  const picked = selected !== ALL_WEEKS && !keys.includes(selected) ? selected : null;
  if (picked) keys.push(picked);
  return keys.flatMap((key) => {
    const week = parseWeekKey(key);
    return week ? [{ key, week, count: counts.get(key) ?? 0, picked: key === picked }] : [];
  });
}

export interface NameOption {
  name: string;
  count: number;
  selected: boolean;
}

export interface ProjectOption extends NameOption {
  /** A registered project can be deleted. */
  registered: boolean;
}

// The most used first, then by name, as the backend orders them.
function ordered<T extends NameOption>(options: Iterable<T>): T[] {
  return [...options].sort((a, b) => {
    if (a.count !== b.count) return b.count - a.count;
    const [x, y] = [nameKey(a.name), nameKey(b.name)];
    return x < y ? -1 : x > y ? 1 : 0;
  });
}

/**
 * A row per project of a session, and per registered project without one. The
 * filtered project is listed even with neither.
 */
export function projectOptions(rows: readonly Row[], registered: readonly string[], selected: string): ProjectOption[] {
  const options = new Map<string, ProjectOption>();
  const option = (name: string): ProjectOption => {
    const key = nameKey(name);
    let found = options.get(key);
    // The newest session says how a name is written.
    if (!found) options.set(key, (found = { name, count: 0, registered: false, selected: sameName(name, selected) }));
    return found;
  };
  for (const row of rows) {
    if (!row.project) continue;
    const found = option(row.project);
    found.count++;
    if (!row.projectDerived) found.registered = true;
  }
  for (const name of registered) option(name).registered = true;
  if (selected) option(selected);
  return ordered(options.values());
}

export function tagOptions(rows: readonly Row[], selected: string): NameOption[] {
  const options = new Map<string, NameOption>();
  const option = (name: string): NameOption => {
    const key = nameKey(name);
    let found = options.get(key);
    if (!found) options.set(key, (found = { name, count: 0, selected: sameName(name, selected) }));
    return found;
  };
  for (const row of rows) for (const tag of row.tags) option(tag).count++;
  if (selected) option(selected);
  return ordered(options.values());
}

export type ProjectRename = { kind: "none" } | { kind: "rename"; to: string } | { kind: "merge"; into: string };

/**
 * What the new name typed for a project asks for. The name of another project
 * means merging into that one (G7).
 */
export function projectRename(name: string, input: string, projects: readonly string[]): ProjectRename {
  const to = input.trim();
  if (!to || to === name) return { kind: "none" };
  const into = sameName(to, name) ? undefined : projects.find((other) => sameName(other, to));
  return into === undefined ? { kind: "rename", to } : { kind: "merge", into };
}

/** The local days some session was last active on, for the calendar's dots. */
export function activeDays(rows: readonly Row[]): Set<string> {
  return new Set(rows.map((row) => dayKey(new Date(row.lastActive))));
}

// ---- The list ----

export function recentCount(rows: readonly Row[], now: number): number {
  return rows.filter((row) => row.lastActive >= now - 7 * DAY).length;
}

export function subtitle(rows: readonly Row[], now: number): string {
  return `${rows.length} sessions · ${recentCount(rows, now)} in the last 7 days`;
}

export interface WeekGroup {
  key: string;
  week: Week;
  rows: Row[];
}

export interface YearGroup {
  /** The ISO week-numbering year. */
  year: number;
  count: number;
  weeks: WeekGroup[];
}

/** Year, then week, then rows, all in the order of the rows given. */
export function groupSessions(rows: readonly Row[]): YearGroup[] {
  const years = new Map<number, YearGroup>();
  const weeks = new Map<string, WeekGroup>();
  for (const row of rows) {
    const week = isoWeek(new Date(row.lastActive));
    const key = weekKey(week);
    let year = years.get(week.year);
    if (!year) years.set(week.year, (year = { year: week.year, count: 0, weeks: [] }));
    let group = weeks.get(key);
    if (!group) {
      weeks.set(key, (group = { key, week, rows: [] }));
      year.weeks.push(group);
    }
    year.count++;
    group.rows.push(row);
  }
  return [...years.values()];
}

export const yearId = (year: number): string => `year:${year}`;
export const weekId = (key: string): string => `week:${key}`;

/**
 * The years and weeks open until the user says otherwise: those of the week
 * filtered, else those of the newest session.
 */
export function openByDefault(groups: readonly YearGroup[], week: string): Set<string> {
  const filtered = week === ALL_WEEKS ? null : parseWeekKey(week);
  if (filtered) return new Set([yearId(filtered.year), weekId(week)]);
  // The rows are newest first.
  const year = groups[0];
  const newest = year?.weeks[0];
  return year && newest ? new Set([yearId(year.year), weekId(newest.key)]) : new Set();
}

export const displayName = (row: Pick<Row, "name" | "title">): string => row.name || row.title || "(empty)";

export const subagentLabel = (count: number): string => `${count} ${count === 1 ? "subagent" : "subagents"}`;

/** What follows the TL;DR of a session that has a summary (spec 02 section 8.8). */
export function summaryNotes(row: Pick<Row, "tldr" | "summaryStale" | "suggestionPending">): string {
  const notes = (row.summaryStale ? " · outdated" : "") + (row.suggestionPending ? " · ◇ suggestions" : "");
  // With no TL;DR there is nothing to separate the first note from.
  return row.tldr ? notes : notes.replace(/^ · /, "");
}
