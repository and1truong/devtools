// What the sections of a session's panel say (spec 02b sections 9.2 to 9.7):
// their figures, the line a collapsed one shows and the color of their dot.

import type { Count, Detail, Insight, Stats, Usage } from "../mygo.ts";
import { compact, count, duration, money } from "./formats.ts";

export type Status = "running" | "warning" | "ok";

const plural = (n: number, one: string, many = `${one}s`) => `${count(n, "en-US")} ${n === 1 ? one : many}`;

/** "name × N" for each, as "high × 2". */
export const times = (list: readonly Count[]): string => list.map((item) => `${item.name} × ${item.count}`).join(", ");

// ---- Insights ----

/** The kinds the Insights section has a block for: the summary has its own. */
export const panelKinds = (kinds: readonly string[]): string[] => kinds.filter((kind) => kind !== "summary");

/** Whether the session file has changed since the insight was made (spec 03 section 10). */
export function isStale(insight: Pick<Insight, "srcSize" | "srcMod">, detail: Pick<Detail, "size" | "fileMod">): boolean {
  return insight.srcSize !== detail.size || insight.srcMod !== detail.fileMod;
}

export function insightsPreview(kinds: readonly string[], insights: readonly Insight[], running: readonly string[]): string {
  if (running.length > 0) return "running…";
  const made = kinds.filter((kind) => insights.some((insight) => insight.kind === kind));
  return made.length > 0 ? made.map((kind) => `${kind} ✓`).join(" · ") : "none yet";
}

export function insightsStatus(
  kinds: readonly string[],
  insights: readonly Insight[],
  running: readonly string[],
  detail: Pick<Detail, "size" | "fileMod">,
): Status {
  if (running.length > 0) return "running";
  const stale = insights.some((insight) => kinds.includes(insight.kind) && isStale(insight, detail));
  return stale ? "warning" : "ok";
}

// ---- Overview ----

/** "12 · 1 errors · 2 failed requests". */
export function toolCallsLine({ toolCalls, toolErrors, failedRequests }: Stats): string {
  return [
    count(toolCalls, "en-US"),
    toolErrors > 0 ? `${toolErrors} errors` : "",
    failedRequests > 0 ? `${failedRequests} failed requests` : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

export function activeTime({ started, activeMs, wallMs }: Stats): { value: string; label: string } {
  if (!started) return { value: "—", label: "no timestamps" };
  return { value: duration(activeMs), label: `active · ${duration(wallMs)} wall` };
}

export const fileSize = (bytes: number): string => `${count(Math.ceil(bytes / 1024), "en-US")} KB`;

export const overviewPreview = (detail: Detail): string =>
  `${plural(detail.stats.messages, "message")} · ${money(detail.cost, detail.unknownPrice)}`;

/** A warning when part of the session could not be read. */
export const overviewStatus = (detail: Pick<Detail, "badLines" | "unreadableSubagents">): Status =>
  detail.badLines > 0 || detail.unreadableSubagents > 0 ? "warning" : "ok";

// ---- Tools ----

/** Each tool with the length of its bar, in percent of the most used one. */
export function toolBars(tools: readonly Count[]): (Count & { percent: number })[] {
  const most = Math.max(0, ...tools.map((tool) => tool.count));
  return tools.map((tool) => ({ ...tool, percent: most > 0 ? (tool.count / most) * 100 : 0 }));
}

export const toolsPreview = (stats: Stats): string =>
  stats.toolCalls > 0 ? plural(stats.toolCalls, "tool call") : "no tool calls";

// ---- Models and tokens ----

export interface TokenPart {
  key: "input" | "output" | "cache-read" | "cache-write";
  label: string;
  value: number;
  percent: number;
}

export function tokenParts(usage: Usage): { parts: TokenPart[]; total: number } {
  const values = [
    ["input", "input", usage.input],
    ["output", "output", usage.output],
    ["cache-read", "cache read", usage.cacheRead],
    ["cache-write", "cache write", usage.cacheWrite],
  ] as const;
  const total = values.reduce((sum, [, , value]) => sum + value, 0);
  const parts = values.map(([key, label, value]) => ({ key, label, value, percent: total > 0 ? (value / total) * 100 : 0 }));
  return { parts, total };
}

export const modelsPreview = (stats: Stats): string =>
  `${plural(stats.models.length, "model")} · ${compact(tokenParts(stats.usage).total)} tokens`;

// ---- In this session and Events ----

export const userMessagesPreview = (n: number): string => (n > 0 ? plural(n, "user message") : "No user messages.");

export const eventsPreview = (events: readonly Count[]): string =>
  events.length > 0
    ? plural(
        events.reduce((sum, event) => sum + event.count, 0),
        "event",
      )
    : "No other events.";

export const eventsStatus = (stats: Pick<Stats, "failedRequests">): Status => (stats.failedRequests > 0 ? "warning" : "ok");
