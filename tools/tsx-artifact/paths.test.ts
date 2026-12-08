import { describe, expect, test } from "bun:test";

import sensitive from "../../ccviewer/internal/artifacts/sensitive.json";
import { checkDuplicates, checkPath, checkReserved, isLeftOut, isSensitiveName, pathProblem } from "./paths";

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

// The list of ccviewer/internal/artifacts/sensitive.json, which the app's Go code
// matches with path.Match (TestSensitiveList there holds it to the same shape).
describe("sensitive names", () => {
  test("every pattern is lowercase, with no special character but *", () => {
    expect(sensitive.names.length).toBeGreaterThanOrEqual(27);
    for (const pattern of sensitive.names) {
      expect(pattern).toBe(pattern.toLowerCase());
      expect(pattern).not.toMatch(/^$|[?[\]\\/]/);
    }
  });

  // One name for each pattern, made from it.
  test.each(sensitive.names)("%s covers its names, in either case", (pattern) => {
    const name = pattern.replace("*", "x");
    expect(isSensitiveName(name)).toBe(true);
    expect(isSensitiveName(name.toUpperCase())).toBe(true);
    expect(isSensitiveName(`${name}.md`)).toBe(pattern.endsWith("*"));
  });

  test.each([
    "serviceAccountKey.json",
    "a.TFState.BACKUP",
    "id_rsa.pub",
    ".env",
    "line\nbreak.pem",
    // As strings.ToLower of Go has it.
    "\u0130D_RSA",
  ])("%j is one", (name) => {
    expect(isSensitiveName(name)).toBe(true);
  });

  test.each([
    "apem",
    "a.pemx",
    "tfstate.backup",
    "a.tfstate-backup",
    "a.sqlite_wal",
    "sqlite3",
    "my-secrets.yml",
    "secrets.ym",
    "myServiceAccountKey.json",
    "serviceAccountKey-2.json",
    "my_id_rsa",
    "env.ts",
    "credentials.md",
  ])("%j is not", (name) => {
    expect(isSensitiveName(name)).toBe(false);
  });

  test("a file is left out by its own name or that of a folder it is in", () => {
    for (const path of [".a.ts", ".git/a.ts", "a/Node_Modules/b.js", "__MACOSX/a.ts", "a/id_rsa.ts"]) {
      expect(isLeftOut(path)).toBe(true);
    }
    // A name of the list says nothing about a folder.
    for (const path of ["index.tsx", "a.key/b.ts", "node_modules", "lib/node_modules.ts"]) {
      expect(isLeftOut(path)).toBe(false);
    }
  });
});
