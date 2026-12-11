import { afterEach, describe, expect, test } from "bun:test";
import { openTab, tabPath } from "./tabs.ts";

const real = (globalThis as { window?: unknown }).window;
afterEach(() => {
  (globalThis as { window?: unknown }).window = real;
});

function fakeWindow(): [string, string, string][] {
  const calls: [string, string, string][] = [];
  (globalThis as { window?: unknown }).window = {
    open: (...args: [string, string, string]) => {
      calls.push(args);
      return null;
    },
  };
  return calls;
}

describe("tabs", () => {
  test("opens a route of the app with noopener, synchronously", () => {
    const calls = fakeWindow();
    openTab("/s/x/m/1b2c?week=all");
    expect(calls).toEqual([["/s/x/m/1b2c?week=all", "_blank", "noopener,noreferrer"]]);
  });

  test("opens an artifact tab, with or without a file", () => {
    const calls = fakeWindow();
    openTab("/open/artifact/my-art");
    openTab(`/open/artifact/my-art?file=${encodeURIComponent("a b/c'(d).html")}`);
    expect(calls.map((call) => call[0])).toEqual([
      "/open/artifact/my-art",
      "/open/artifact/my-art?file=a%20b%2Fc'(d).html",
    ]);
  });

  test("refuses everything else, and opens nothing", () => {
    const calls = fakeWindow();
    for (const path of [
      "",
      "https://example.com/",
      "//example.com/",
      "/\\example.com",
      "javascript:alert(1)",
      "/a b",
    ]) {
      expect(() => openTab(path)).toThrow("bad route");
    }
    expect(calls).toEqual([]);
  });

  test("tabPath", () => {
    expect(tabPath("/artifacts/spike")).toBe(true);
    expect(tabPath("/open/artifact/x?file=%2e%2e")).toBe(true);
    expect(tabPath("https://x/")).toBe(false);
  });
});
