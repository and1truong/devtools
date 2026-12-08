import { describe, expect, test } from "bun:test";
import type { Block, Entry, Turn } from "../mygo.ts";
import {
  argumentsText,
  bashCommand,
  compactLine,
  firstLine,
  fullCallSource,
  idleLabel,
  isClipped,
  type Item,
  layoutConversation,
  omittedIndexes,
  shownCall,
  toolStatus,
  turnFooter,
} from "./conversation.ts";

const MINUTE = 60_000;

function entry(index: number, minute: number, role: string, inline = role === "user" || role === "assistant"): Entry {
  const base = { index, id: `e${index}`, parentId: "", time: minute * MINUTE, endTime: 0, inline };
  return role === "notification"
    ? { ...base, type: "notification", notification: { kind: "informational", text: "note\nmore" } }
    : { ...base, type: "message", message: message(role) };
}

function message(role: string) {
  return { role, blocks: [], model: "", effort: "", stopReason: "", cost: 0, unknownPrice: false, apiError: false };
}

function turn(user: number, first: number, last: number): Turn {
  const usage = { input: 1200, output: 30, cacheRead: 2_500_000, cacheWrite: 5 };
  return { user, first, last, start: 0, end: 0, durationMs: 65_000, usage, cost: 1.5, subagentCost: 0, hot: true };
}

const shape = (items: Item[]): string =>
  items
    .map((item) => {
      if (item.kind === "idle") return idleLabel(item.ms);
      if (item.kind === "turn") return `[${shape(item.items)}]${item.done ? "$" : "…"}`;
      return `${item.compact ? "~" : ""}${item.entry.index}`;
    })
    .join(" ");

// A user message, a reply, its tool result, a note, the next reply, and a second turn.
const entries = [
  entry(0, 1, "user"),
  entry(1, 2, "assistant"),
  entry(2, 3, "tool-result", false),
  entry(3, 4, "notification", false),
  entry(4, 5, "assistant"),
  entry(5, 20, "user"),
  entry(6, 21, "assistant"),
];
const turns = [turn(0, 1, 4), turn(5, 6, 6)];

describe("layoutConversation", () => {
  test("shows inline entries, never a tool result, grouped by turn", () => {
    expect(shape(layoutConversation(entries, turns, false))).toBe("0 [1 4]$ idle 15m 5 [6]$");
  });

  test("all events adds the others as compact lines, still no tool result", () => {
    expect(shape(layoutConversation(entries, turns, true))).toBe("0 [1 ~3 4]$ idle 15m 5 [6]$");
  });

  test("a turn is done once its last entry is loaded, also when that one is not shown", () => {
    expect(shape(layoutConversation(entries.slice(0, 2), turns, false))).toBe("0 [1]…");
    const ending = [turn(0, 1, 2)];
    expect(shape(layoutConversation(entries.slice(0, 3), ending, false))).toBe("0 [1]$");
  });

  test("idle time is between entries that follow each other, hidden ones included", () => {
    // A tool that ran for four minutes twice is not idle time.
    const busy = [entry(0, 1, "assistant"), entry(1, 5, "tool-result", false), entry(2, 9, "assistant")];
    expect(shape(layoutConversation(busy, [], false))).toBe("0 2");
    // A pause before a hidden entry is said before the next shown one.
    const hidden = [entry(0, 1, "user"), entry(1, 11, "notification", false), entry(2, 12, "assistant")];
    expect(shape(layoutConversation(hidden, [turn(0, 2, 2)], false))).toBe("0 idle 10m [2]$");
    // Inside a turn, and not before an entry without a time.
    const inside = [entry(0, 1, "assistant"), entry(1, 0, "assistant"), entry(2, 7, "assistant")];
    expect(shape(layoutConversation(inside, [turn(-1, 0, 2)], false))).toBe("[0 1 idle 6m 2]$");
  });

  test("an end time counts as activity", () => {
    const long = [{ ...entry(0, 1, "assistant"), endTime: 9 * MINUTE }, entry(1, 10, "assistant")];
    expect(shape(layoutConversation(long, [], false))).toBe("0 1");
  });
});

describe("labels", () => {
  test("idle time", () => {
    expect(idleLabel(12 * MINUTE + 59_000)).toBe("idle 12m");
    expect(idleLabel(125 * MINUTE)).toBe("idle 2h 5m");
  });

  test("the footer of a turn", () => {
    expect(turnFooter(turn(0, 1, 1))).toBe("1m 5s · 1.2k in · 30 out · 2.50M cached · $1.50");
    expect(turnFooter({ ...turn(0, 1, 1), unknownPrice: true })).toEndWith("≥$1.50");
  });

  test("the line of a hidden event", () => {
    expect(compactLine(entry(0, 0, "notification", false))).toBe("informational · note");
    const timed = entry(0, 0, "notification", false);
    timed.notification = { kind: "turn_duration", level: "info", durationMs: 12_000 };
    expect(compactLine(timed)).toBe("turn_duration (info) · 12s");
    const system = entry(0, 0, "system-prompt", false);
    system.message!.blocks = [{ index: 0, type: "text", text: "\n You are helpful.\nMore." }];
    expect(compactLine(system)).toBe("system prompt · You are helpful.");
    expect(firstLine("x".repeat(300))).toBe(`${"x".repeat(200)}…`);
  });
});

describe("tool calls", () => {
  const block: Block = { index: 0, type: "tool_use", name: "Bash" };
  const result = { isError: false, text: "", stdout: "", stderr: "", truncated: false };

  test("status", () => {
    expect(toolStatus(block)).toBe("no result");
    expect(toolStatus({ ...block, result })).toBe("ok");
    expect(toolStatus({ ...block, result: { ...result, isError: true } })).toBe("error");
  });

  test("every flag of a page counts", () => {
    expect(isClipped(block)).toBe(false);
    expect(isClipped({ ...block, truncated: true })).toBe(true);
    expect(isClipped({ ...block, inputTruncated: true })).toBe(true);
    expect(isClipped({ ...block, result: { ...result, truncated: true } })).toBe(true);
  });

  test("the arguments alone are fetched when only they were cut", () => {
    expect(fullCallSource({ ...block, inputTruncated: true })).toBe("input");
    expect(fullCallSource({ ...block, inputTruncated: true, result })).toBe("input");
    expect(fullCallSource({ ...block, inputTruncated: true, result: { ...result, truncated: true } })).toBe("call");
    expect(fullCallSource({ ...block, result: { ...result, truncated: true } })).toBe("call");
  });

  test("what was fetched takes the place of what was cut", () => {
    const cut: Block = { ...block, input: { command: "l" }, inputTruncated: true };
    expect(shownCall(cut, null)).toBe(cut);
    const input = { command: "ls" };
    expect(shownCall(cut, { input })).toEqual({ ...block, input, inputTruncated: false });
    // A result that came after the arguments were fetched still shows.
    expect(shownCall({ ...cut, result }, { input }).result).toBe(result);
    const call: Block = { ...block, input };
    expect(shownCall(cut, { call })).toBe(call);
    expect(isClipped(shownCall(cut, { input }))).toBe(false);
  });

  test("arguments", () => {
    expect(bashCommand({ command: "ls -l" })).toBe("ls -l");
    for (const input of [undefined, null, "ls", { command: 3 }, {}]) expect(bashCommand(input)).toBeNull();
    expect(argumentsText({ a: [1] })).toBe('{\n  "a": [\n    1\n  ]\n}');
    expect(argumentsText(undefined)).toBeNull();
  });

  test("the blocks a page left out follow its last one", () => {
    const blocks = [{ index: 0, type: "text" }, { index: 499, type: "text" }];
    expect(omittedIndexes(blocks, 120, 0, 50)).toEqual(Array.from({ length: 50 }, (_, i) => 500 + i));
    expect(omittedIndexes(blocks, 120, 100, 50)).toHaveLength(20);
    expect(omittedIndexes(blocks, 120, 120, 50)).toEqual([]);
    expect(omittedIndexes([], 2, 0, 50)).toEqual([0, 1]);
  });
});
