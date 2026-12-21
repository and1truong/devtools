import { describe, expect, test } from "bun:test";
import { isSource, SOURCES, sourceOfFile } from "./source.ts";

describe("sourceOfFile", () => {
  test("a Claude Code key is a transcript path, a Devin key an id", () => {
    expect(sourceOfFile("a/b/11111111-1111-4111-8111-111111111111.jsonl")).toBe("claude");
    expect(sourceOfFile("impossible-band")).toBe("devin");
    expect(sourceOfFile("little-word")).toBe("devin");
  });
});

test("the sources and their names", () => {
  expect(SOURCES).toEqual(["claude", "devin"]);
  expect(isSource("claude")).toBe(true);
  expect(isSource("devin")).toBe(true);
  expect(isSource("other")).toBe(false);
});
