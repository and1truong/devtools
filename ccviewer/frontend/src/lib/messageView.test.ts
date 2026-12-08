import { describe, expect, test } from "bun:test";
import type { Block, Message, MessageRef } from "../mygo.ts";
import {
  currentTurn,
  infoParts,
  messageTitle,
  missingParts,
  neighborPreview,
  roleName,
  splitBlocks,
  systemPromptText,
  wholeParts,
} from "./messageView.ts";

const message = (over: Partial<Message>): Message => ({
  role: "assistant",
  blocks: [],
  model: "",
  effort: "",
  stopReason: "",
  cost: 0,
  unknownPrice: false,
  apiError: false,
  ...over,
});

const block = (index: number, type: string, text?: string): Block => ({ index, type, ...(text !== undefined && { text }) });

describe("the header", () => {
  test("the title says what the message is", () => {
    const time = new Date(2026, 2, 3, 14, 5, 9).getTime();
    expect(messageTitle("user", time, "en-GB")).toBe("User message at 14:05:09");
    expect(messageTitle("assistant", time, "en-GB")).toBe("Reply at 14:05:09");
    expect(messageTitle("system-prompt", time, "en-GB")).toBe("System prompt at 14:05:09");
    expect(messageTitle("narrator", time, "en-GB")).toBe("narrator at 14:05:09");
    expect(messageTitle("user", 0)).toBe("User message");
    expect(roleName("system-prompt")).toBe("system prompt");
  });

  test("the info line holds what there is", () => {
    const reply = message({
      model: "claude-opus-5-5",
      effort: "high",
      usage: { input: 1000, output: 20, cacheRead: 3_000_000, cacheWrite: 0 },
      cost: 1.5,
      stopReason: "end_turn",
    });
    expect(infoParts(reply, "a-1")).toEqual([
      "claude-opus-5-5",
      "high",
      "1.0k in · 20 out · 3.00M cached",
      "$1.50",
      "end_turn",
      "msg a-1",
    ]);
    expect(infoParts(message({ role: "user" }), "u-1")).toEqual(["msg u-1"]);
    expect(infoParts(message({ unknownPrice: true }), "a-2")).toEqual(["≥$0.00", "msg a-2"]);
  });
});

describe("neighbors and turns", () => {
  test("a message of tool calls only says so", () => {
    expect(neighborPreview("")).toBe("(tool calls only)");
    expect(neighborPreview("Water the mint.")).toBe("Water the mint.");
  });

  test("the current turn is that of the user message at or before it", () => {
    const ref = (id: string): MessageRef => ({ id, role: "user", time: 0, preview: "" });
    const nav = ["s", "u1", "a1", "a2", "u2", "a3"].map(ref);
    const users = [ref("u1"), ref("u2")];
    expect(currentTurn(nav, users, "s")).toBe(-1);
    expect(currentTurn(nav, users, "u1")).toBe(0);
    expect(currentTurn(nav, users, "a2")).toBe(0);
    expect(currentTurn(nav, users, "u2")).toBe(1);
    expect(currentTurn(nav, users, "a3")).toBe(1);
    expect(currentTurn(nav, users, "gone")).toBe(-1);
  });
});

describe("content", () => {
  test("tool calls are listed apart from the rest", () => {
    const { content, calls } = splitBlocks([block(0, "thinking"), block(1, "tool_use"), block(2, "text"), block(3, "tool_use")]);
    expect(content.map((b) => b.index)).toEqual([0, 2]);
    expect(calls.map((b) => b.index)).toEqual([1, 3]);
  });

  test("a system prompt asks for the parts cut, emptied or left out", () => {
    const blocks = [block(0, "text", "a"), { ...block(1, "text", "b"), truncated: true }, { ...block(2, "text"), truncated: true }];
    expect(missingParts(message({ blocks, omittedBlocks: 2 }))).toEqual([1, 2, 3, 4]);
    expect(missingParts(message({ blocks: [block(0, "text", "a")] }))).toEqual([]);

    // A part without room says so until it is fetched.
    expect(systemPromptText(blocks)).toBe('[\n  "a",\n  "b",\n  "[not shown]"\n]');
    const whole = wholeParts(blocks, [block(1, "text", "bb"), block(2, "text", "c"), block(3, "text", "d")]);
    expect(whole.map((b) => b.text)).toEqual(["a", "bb", "c", "d"]);
  });

  test("a system prompt of one part is its text, of several their JSON", () => {
    expect(systemPromptText([block(0, "text", "You help.")])).toBe("You help.");
    expect(systemPromptText([block(0, "text", "a"), block(1, "text", "b")])).toBe('[\n  "a",\n  "b"\n]');
  });
});
