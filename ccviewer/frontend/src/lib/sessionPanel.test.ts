import { describe, expect, test } from "bun:test";
import type { Detail, Insight, Stats } from "../mygo.ts";
import {
  activeTime,
  eventsPreview,
  eventsStatus,
  fileSize,
  insightsPreview,
  insightsStatus,
  isStale,
  overviewStatus,
  panelKinds,
  times,
  tokenParts,
  toolBars,
  toolCallsLine,
  toolsPreview,
  userMessagesPreview,
} from "./sessionPanel.ts";

const stats = (over: Partial<Stats>): Stats => ({
  messages: 0,
  toolCalls: 0,
  toolErrors: 0,
  failedRequests: 0,
  thinkingBlocks: 0,
  started: 0,
  lastActive: 0,
  activeMs: 0,
  wallMs: 0,
  usage: { input: 0, output: 0, cacheRead: 0, cacheWrite: 0 },
  tools: [],
  models: [],
  efforts: [],
  stopReasons: [],
  events: [],
  ...over,
});

const file = { size: 10, fileMod: 20 } as Detail;
const insight = (kind: string, srcSize = 10, srcMod = 20) => ({ kind, srcSize, srcMod }) as Insight;

describe("insights", () => {
  test("the summary has no block", () => {
    expect(panelKinds(["learnings", "summary", "risks"])).toEqual(["learnings", "risks"]);
  });

  test("stale when the size or the time of the file differ", () => {
    expect(isStale(insight("learnings"), file)).toBe(false);
    expect(isStale(insight("learnings", 11), file)).toBe(true);
    expect(isStale(insight("learnings", 10, 21), file)).toBe(true);
  });

  test("the preview line", () => {
    expect(insightsPreview(["learnings"], [], [])).toBe("none yet");
    expect(insightsPreview(["learnings"], [insight("summary")], [])).toBe("none yet");
    expect(insightsPreview(["learnings"], [insight("learnings")], [])).toBe("learnings ✓");
    expect(insightsPreview(["learnings"], [insight("learnings")], ["learnings"])).toBe("running…");
  });

  test("the dot", () => {
    expect(insightsStatus(["learnings"], [], [], file)).toBe("ok");
    expect(insightsStatus(["learnings"], [insight("learnings", 1)], [], file)).toBe("warning");
    expect(insightsStatus(["learnings"], [insight("summary", 1)], [], file)).toBe("ok");
    expect(insightsStatus(["learnings"], [insight("learnings", 1)], ["learnings"], file)).toBe("running");
  });
});

describe("overview", () => {
  test("tool calls name errors and failed requests only when there are any", () => {
    expect(toolCallsLine(stats({ toolCalls: 1234 }))).toBe("1,234");
    expect(toolCallsLine(stats({ toolCalls: 3, toolErrors: 1 }))).toBe("3 · 1 errors");
    expect(toolCallsLine(stats({ toolCalls: 3, toolErrors: 1, failedRequests: 2 }))).toBe(
      "3 · 1 errors · 2 failed requests",
    );
    expect(toolCallsLine(stats({ failedRequests: 2 }))).toBe("0 · 2 failed requests");
  });

  test("active time, and the dash without timestamps", () => {
    expect(activeTime(stats({ started: 1, activeMs: 90_000, wallMs: 3_900_000 }))).toEqual({
      value: "1m 30s",
      label: "active · 1h 5m wall",
    });
    expect(activeTime(stats({}))).toEqual({ value: "—", label: "no timestamps" });
  });

  test("file size and the warning for what was not read", () => {
    expect(fileSize(1)).toBe("1 KB");
    expect(fileSize(2_048_000)).toBe("2,000 KB");
    expect(overviewStatus({ badLines: 0, unreadableSubagents: 0 })).toBe("ok");
    expect(overviewStatus({ badLines: 1, unreadableSubagents: 0 })).toBe("warning");
    expect(overviewStatus({ badLines: 0, unreadableSubagents: 1 })).toBe("warning");
  });
});

describe("tools, tokens and events", () => {
  test("bars are proportional to the most used tool", () => {
    expect(toolBars([{ name: "Bash", count: 4 }, { name: "Read", count: 1 }]).map((t) => t.percent)).toEqual([100, 25]);
    expect(toolBars([])).toEqual([]);
    expect(toolsPreview(stats({ toolCalls: 1 }))).toBe("1 tool call");
    expect(toolsPreview(stats({}))).toBe("no tool calls");
  });

  test("the token bar", () => {
    const { parts, total } = tokenParts({ input: 1, output: 2, cacheRead: 3, cacheWrite: 4 });
    expect(total).toBe(10);
    expect(parts.map((p) => [p.label, p.percent])).toEqual([
      ["input", 10],
      ["output", 20],
      ["cache read", 30],
      ["cache write", 40],
    ]);
    expect(tokenParts({ input: 0, output: 0, cacheRead: 0, cacheWrite: 0 }).parts.every((p) => p.percent === 0)).toBe(true);
  });

  test("counts read name × N", () => {
    expect(times([{ name: "high", count: 2 }, { name: "low", count: 1 }])).toBe("high × 2, low × 1");
  });

  test("events and user messages", () => {
    expect(eventsPreview([])).toBe("No other events.");
    expect(eventsPreview([{ name: "mode", count: 2 }])).toBe("2 events");
    expect(eventsStatus(stats({ failedRequests: 1 }))).toBe("warning");
    expect(eventsStatus(stats({}))).toBe("ok");
    expect(userMessagesPreview(0)).toBe("No user messages.");
    expect(userMessagesPreview(1)).toBe("1 user message");
  });
});
