// What the artifact list shows (spec 09 lines 59 and 61): search, tag filter,
// sort, the tag row, the result line and the texts of a card.

import type { Artifact, ArtifactTag } from "../mygo.ts";
import { fold, isSearch, tagKey } from "./fold.ts";
import type { ArtifactSort } from "./storage.ts";

// ---- Filter and sort ----

/** The tags of an address, each once. */
export function selectedTags(tags: readonly string[]): string[] {
  const found = new Map<string, string>();
  for (const tag of tags) {
    const key = tagKey(tag);
    if (key && !found.has(key)) found.set(key, tag);
  }
  return [...found.values()];
}

/** The selection with the tag taken out, or put in if it was not there. */
export function toggleTag(selected: readonly string[], tag: string): string[] {
  const key = tagKey(tag);
  const others = selected.filter((other) => tagKey(other) !== key);
  return others.length < selected.length ? others : [...selected, tag];
}

export const isFiltered = (search: string, tags: readonly string[]): boolean => isSearch(search) || tags.length > 0;

/**
 * The artifacts that have every tag, and hold the text in their title,
 * description, id or one of their tags, accents and case aside.
 */
export function filterArtifacts(artifacts: readonly Artifact[], search: string, tags: readonly string[]): Artifact[] {
  const wanted = isSearch(search) ? fold(search) : "";
  const keys = tags.map(tagKey);
  return artifacts.filter((artifact) => {
    const own = new Set(artifact.tags.map(tagKey));
    return (
      keys.every((key) => own.has(key)) &&
      (!wanted ||
        [artifact.title, artifact.description, artifact.id, ...artifact.tags].some((field) => fold(field).includes(wanted)))
    );
  });
}

export const SORTS: readonly (readonly [ArtifactSort, string])[] = [
  ["newest", "Newest first"],
  ["oldest", "Oldest first"],
  ["title", "Title A to Z"],
];

const byId = (a: Artifact, b: Artifact) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

const orders: Record<ArtifactSort, (a: Artifact, b: Artifact) => number> = {
  newest: (a, b) => b.createdAt - a.createdAt || byId(a, b),
  oldest: (a, b) => a.createdAt - b.createdAt || byId(a, b),
  title: (a, b) => a.title.localeCompare(b.title) || byId(a, b),
};

export function sortArtifacts(artifacts: readonly Artifact[], sort: ArtifactSort): Artifact[] {
  return [...artifacts].sort(orders[sort]);
}

// ---- The tag row ----

export interface TagChoice {
  name: string;
  count: number;
  selected: boolean;
}

/**
 * Every tag with its count, in the order given, which is the most used first. A
 * selected tag that no artifact has comes last with 0, so it can be taken off.
 */
export function tagChoices(tags: readonly ArtifactTag[], selected: readonly string[]): TagChoice[] {
  const wanted = new Map(selected.map((tag) => [tagKey(tag), tag]));
  const choices = tags.map(({ name, count }) => ({ name, count, selected: wanted.delete(tagKey(name)) }));
  return [...choices, ...[...wanted.values()].map((name) => ({ name, count: 0, selected: true }))];
}

const ROW_CHIPS = 10;
const ROW_OTHERS = 7;

/** The chips of the row: the selected tags and the 7 most used others, 10 at most. */
export function rowChoices(choices: readonly TagChoice[]): TagChoice[] {
  const selected = choices.filter((choice) => choice.selected).slice(0, ROW_CHIPS);
  const others = choices.filter((choice) => !choice.selected).slice(0, Math.min(ROW_OTHERS, ROW_CHIPS - selected.length));
  const shown = new Set([...selected, ...others]);
  // In the order of the counts, so a chip stays put when it is clicked.
  return choices.filter((choice) => shown.has(choice));
}

/** The choices whose name holds the text typed into "Filter tags". */
export function findChoices(choices: readonly TagChoice[], text: string): TagChoice[] {
  const wanted = fold(text.trim());
  return choices.filter((choice) => fold(choice.name).includes(wanted));
}

// ---- Texts ----

const artifacts = (count: number) => (count === 1 ? "artifact" : "artifacts");

export function resultLine(shown: number, total: number, search: string, tags: readonly string[]): string {
  if (!isFiltered(search, tags)) return `${total} ${artifacts(total)}`;
  const tagged = tags.length > 0 ? ` tagged ${tags.join(" and ")}` : "";
  return `${shown} of ${total} ${artifacts(total)}${tagged}`;
}

export const KIND_BADGES: Record<string, string> = { html: "HTML", md: "MD", tsx: "TSX" };

const GRID_CHIPS = 3;

/** The tags a card shows and how many it leaves out, which only a grid does. */
export function cardTags(tags: readonly string[], layout: "grid" | "list"): { shown: string[]; more: number } {
  const shown = layout === "grid" ? tags.slice(0, GRID_CHIPS) : [...tags];
  return { shown, more: tags.length - shown.length };
}

const DATE = new Intl.DateTimeFormat("en-US", { month: "short", day: "numeric", year: "numeric" });

/** "Mar 3, 2026", in local time. */
export const cardDate = (ms: number): string => DATE.format(ms);

/** The folder of an artifact, or a file in it, in the form of the system's paths. */
export function itemPath(itemsDir: string, id: string, entry?: string): string {
  // Only a Windows path has backslashes and no slash.
  const separator = itemsDir.includes("\\") && !itemsDir.includes("/") ? "\\" : "/";
  return [itemsDir, id, ...(entry === undefined ? [] : [entry])].join(separator);
}
