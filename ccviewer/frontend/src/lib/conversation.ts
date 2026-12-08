// The conversation of a session as it is laid out (docs/plan/03-gap-decisions.md
// G5 item 5): which entries show, where turns begin and end, and the idle time
// between them.

import type { Block, Entry, Turn } from "../mygo.ts";
import { compact, duration, money } from "./formats.ts";

/** A pause from which two entries are apart (the backend's IdleGap). */
export const IDLE_MS = 5 * 60 * 1000;

export type Item =
  | { kind: "idle"; key: string; ms: number }
  /** compact marks what shows only with all events, as one grey line. */
  | { kind: "entry"; key: string; entry: Entry; compact: boolean }
  /** done once its last entry is loaded; the footer shows then. */
  | { kind: "turn"; key: string; turn: Turn; items: Item[]; done: boolean };

// A tool result is shown with the call it answers, never on its own (G3).
const isShown = (entry: Entry, showAll: boolean) => entry.message?.role !== "tool-result" && (entry.inline || showAll);

/**
 * The items of the entries loaded so far, which start at the first one. Only
 * what the entries mark as inline shows, unless showAll.
 */
export function layoutConversation(entries: readonly Entry[], turns: readonly Turn[], showAll: boolean): Item[] {
  const items: Item[] = [];
  const starts = new Map(turns.map((turn) => [turn.first, turn]));
  let open: Extract<Item, { kind: "turn" }> | null = null;
  // The end of what came before, and the idle time not yet said.
  let end = 0;
  let idle = 0;

  for (const entry of entries) {
    if (entry.time > 0 && end > 0 && entry.time - end >= IDLE_MS) idle += entry.time - end;
    end = Math.max(end, entry.time, entry.endTime);

    const shown = isShown(entry, showAll);
    const pause = (into: Item[]) => {
      if (shown && idle > 0) {
        into.push({ kind: "idle", key: `idle-${entry.index}`, ms: idle });
        idle = 0;
      }
    };
    const turn = starts.get(entry.index);
    if (turn) {
      pause(items);
      open = { kind: "turn", key: `turn-${turn.first}`, turn, items: [], done: false };
      items.push(open);
    }
    const into: Item[] = open ? open.items : items;
    pause(into);
    if (shown) into.push({ kind: "entry", key: `entry-${entry.index}`, entry, compact: !entry.inline });
    if (open && entry.index >= open.turn.last) {
      open.done = true;
      open = null;
    }
  }
  return items;
}

/** "idle 12m" or "idle 2h 5m". */
export function idleLabel(ms: number): string {
  const minutes = Math.floor(ms / 60_000);
  return minutes < 60 ? `idle ${minutes}m` : `idle ${Math.floor(minutes / 60)}h ${minutes % 60}m`;
}

/** Duration, tokens and cost of a turn. */
export function turnFooter(turn: Turn): string {
  const { input, output, cacheRead } = turn.usage;
  return [
    duration(turn.durationMs),
    `${compact(input)} in · ${compact(output)} out · ${compact(cacheRead)} cached`,
    money(turn.cost, turn.unknownPrice),
  ].join(" · ");
}

/** The first line of a text with something on it, cut to max characters. */
export function firstLine(text: string, max = 200): string {
  const line = /[^\s][^\n]*/.exec(text)?.[0].trimEnd() ?? "";
  return line.length > max ? `${line.slice(0, max)}…` : line;
}

/** The one grey line of an entry that is not inline. */
export function compactLine(entry: Entry): string {
  const { notification, message } = entry;
  if (notification) {
    const kind = notification.level ? `${notification.kind} (${notification.level})` : notification.kind;
    const detail = notification.durationMs ? duration(notification.durationMs) : firstLine(notification.text ?? "");
    return detail ? `${kind} · ${detail}` : kind;
  }
  if (message) {
    const role = message.role === "system-prompt" ? "system prompt" : message.role;
    const detail = firstLine(message.blocks.find((block) => block.text)?.text ?? "");
    return detail ? `${role} · ${detail}` : role;
  }
  return entry.type;
}

// ---- Tool calls ----

export function toolStatus(block: Block): "ok" | "error" | "no result" {
  return !block.result ? "no result" : block.result.isError ? "error" : "ok";
}

/** Whether the page left out part of a block. */
export function isClipped(block: Block): boolean {
  return Boolean(block.truncated || block.inputTruncated || block.result?.truncated);
}

/**
 * What fetches the rest of a clipped call: its arguments alone when only they
 * were cut (Sessions.ToolInput), else all of it (Sessions.ToolCall).
 */
export function fullCallSource(block: Block): "input" | "call" {
  return block.inputTruncated && !block.result?.truncated ? "input" : "call";
}

export type FetchedCall = { call: Block } | { input: unknown };

/** The call as shown, with what has been fetched of what the page left out. */
export function shownCall(block: Block, fetched: FetchedCall | null): Block {
  if (!fetched) return block;
  // The rest stays the page's, which is read again as the transcript grows.
  return "call" in fetched ? fetched.call : { ...block, input: fetched.input, inputTruncated: false };
}

/** The command of a shell call, or null if its arguments hold none. */
export function bashCommand(input: unknown): string | null {
  const command = (input as { command?: unknown } | null | undefined)?.command;
  return typeof command === "string" ? command : null;
}

/** The arguments of a call as JSON, or null when there are none here. */
export function argumentsText(input: unknown): string | null {
  return input === undefined || input === null ? null : JSON.stringify(input, null, 2);
}

/**
 * The block indexes of the next of the omitted blocks of a message, at most
 * count: they follow the last block of the page.
 */
export function omittedIndexes(blocks: readonly Block[], omitted: number, loaded: number, count: number): number[] {
  const first = (blocks.at(-1)?.index ?? -1) + 1 + loaded;
  return Array.from({ length: Math.max(0, Math.min(count, omitted - loaded)) }, (_, i) => first + i);
}
