import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { checkRoute } from "./route.ts";

// The cases Go's appcore.CheckRoute is tested with.
const cases: { accept: string[]; reject: string[] } = JSON.parse(
  readFileSync(join(import.meta.dir, "../../../core/testdata/check-route.json"), "utf8"),
);

describe("checkRoute", () => {
  test("accepts every route of the shared table", () => {
    expect(cases.accept.length).toBeGreaterThan(0);
    for (const route of cases.accept) expect([route, checkRoute(route)]).toEqual([route, true]);
  });

  test("rejects every route of the shared table", () => {
    expect(cases.reject.length).toBeGreaterThan(0);
    for (const route of cases.reject) expect([route, checkRoute(route)]).toEqual([route, false]);
  });

  test("a bad escape is refused in the path and the fragment, not in the query", () => {
    expect(checkRoute("/a%2")).toBe(false);
    expect(checkRoute("/a#%zz")).toBe(false);
    expect(checkRoute("/a?x=%zz")).toBe(true);
    expect(checkRoute("/a%2Fb")).toBe(true);
  });

  test("the length is bounded", () => {
    expect(checkRoute(`/${"a".repeat(4095)}`)).toBe(true);
    expect(checkRoute(`/${"a".repeat(4096)}`)).toBe(false);
  });

  test("the limit counts UTF-8 bytes, as Go's len does", () => {
    expect(checkRoute(`/${"é".repeat(2047)}`)).toBe(true); // 4095 bytes, 2048 units
    expect(checkRoute(`/${"é".repeat(2048)}`)).toBe(false); // 4097 bytes, 2049 units
    expect(checkRoute(`/${"😀".repeat(1023)}`)).toBe(true); // 4093 bytes
    expect(checkRoute(`/${"😀".repeat(1024)}`)).toBe(false); // 4097 bytes, 2049 units
  });
});
