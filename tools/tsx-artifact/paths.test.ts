import { describe, expect, test } from "bun:test";

import { checkDuplicates, checkPath, checkReserved, pathProblem } from "./paths";

const deep = (segments: number) => Array.from({ length: segments }, () => "a").join("/");

describe("one path", () => {
  test.each([
    "index.tsx",
    "lib/a b/c.ts",
    "báo cáo.csv",
    "..a",
    "a..",
    ".hidden",
    "ab:c.ts/d",
    deep(16),
    "x".repeat(240),
    // 240 bytes, not characters.
    "é".repeat(120),
  ])("%j is fine", (path) => {
    expect(pathProblem(path)).toBeNull();
  });

  test.each([
    "",
    "/etc/hosts",
    "a/",
    "a\\b",
    "a\u0000b",
    "a\nb",
    "a\u007fb",
    "a\u0085b",
    "a\ud800b",
    "C:/x",
    "c:x",
    ".",
    "..",
    "a/./b",
    "a/../b",
    "a//b",
    "__MACOSX/a",
    "a/.DS_Store",
    "x".repeat(241),
    "é".repeat(121),
    deep(17),
  ])("%j is refused", (path) => {
    expect(pathProblem(path)).not.toBeNull();
    expect(() => checkPath(path)).toThrow("unsafe path");
  });
});

describe("duplicates", () => {
  test.each([
    [["a.ts", "a.ts"]],
    [["a.ts", "A.ts"]],
    [["lib/x", "Lib/X"]],
    // Composed and decomposed are one file on a Mac.
    [["caf\u00e9.ts", "cafe\u0301.ts"]],
    // A file where another has a folder, in either order.
    [["a", "a/b"]],
    [["A/b", "a"]],
  ])("%j", (paths) => {
    expect(() => checkDuplicates(paths)).toThrow("duplicate path");
  });

  test("different files in one folder", () => {
    expect(() => checkDuplicates(["a/b", "a/c", "A/d", "ab"])).not.toThrow();
  });
});

describe("reserved names", () => {
  test.each(["index.html", "Index.HTML", "vendor", "vendor/a.js", "Vendor/a.js"])("%j", (path) => {
    expect(() => checkReserved(path)).toThrow("reserved");
  });

  test.each(["index.tsx", "lib/index.html", "lib/vendor/a.js", "vendors/a.js", "vendor.tsx"])("%j is free", (path) => {
    expect(() => checkReserved(path)).not.toThrow();
  });
});
