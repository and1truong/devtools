// What the artifact viewer shows (spec 09 lines 87 to 93): the texts of its
// details, the widths of its frame, when its details are open, and the table of
// contents of a Markdown artifact.

import type { Artifact } from "../mygo.ts";
import { clipChars, fileSize } from "./artifactEdit.ts";
import type { Heading } from "./markdown/parse.ts";

// ---- The widths of the frame ----

export type ViewWidth = "fit" | "768" | "390";

/** The choice, its label and its tooltip. */
export const VIEW_WIDTHS: readonly (readonly [ViewWidth, string, string])[] = [
  ["fit", "Fit", "Fit to window"],
  ["768", "768", "768 px wide"],
  ["390", "390", "390 px wide"],
];

// ---- Texts ----

const KINDS: Record<string, string> = { html: "HTML", md: "Markdown", tsx: "React (TSX)" };

export const typeLine = ({ kind, entry }: Artifact): string => `${KINDS[kind] ?? kind} · ${entry}`;

export const sizeLine = ({ size, files }: Artifact): string =>
  `${fileSize(size)} · ${files} ${files === 1 ? "file" : "files"}`;

const SHOWN_ADDRESS = 200;

/** The start of an address, at most 200 characters of it. */
export function shortAddress(url: string): string {
  const cut = clipChars(url, SHOWN_ADDRESS);
  return cut === url ? url : `${cut}…`;
}

// ---- The details ----

/** Closed, open while pointed at or focused, or open until closed. */
export type Details = "closed" | "peek" | "pinned";

export type DetailsEvent =
  /** The pointer came over them, or the focus into them. */
  | { type: "enter" }
  /** The pointer or the focus left; held tells that the other still holds them. */
  | { type: "leave"; held: boolean }
  /** Their button was clicked. */
  | { type: "click" }
  /** Esc, or a click elsewhere. */
  | { type: "dismiss" };

export function nextDetails(now: Details, event: DetailsEvent): Details {
  switch (event.type) {
    case "enter":
      return now === "closed" ? "peek" : now;
    case "leave":
      return now === "peek" && !event.held ? "closed" : now;
    case "click":
      return now === "pinned" ? "closed" : "pinned";
    case "dismiss":
      return "closed";
  }
}

// ---- Contents ----

/** The headings the table of contents lists: levels 1 to 3. */
export const contentsOf = (headings: readonly Heading[]): Heading[] => headings.filter((heading) => heading.level <= 3);

/**
 * The heading a reader is at: the last whose top is at or above limit, the first
 * while none is, and -1 with no heading. topOf must not fall from one heading
 * to the next, as in a document read downwards; it is asked of a few of them
 * only.
 */
export function headingAt(count: number, topOf: (index: number) => number, limit: number): number {
  let low = 0;
  let high = count - 1;
  while (low < high) {
    const middle = Math.ceil((low + high) / 2);
    if (topOf(middle) <= limit) low = middle;
    else high = middle - 1;
  }
  return count > 0 ? low : -1;
}
