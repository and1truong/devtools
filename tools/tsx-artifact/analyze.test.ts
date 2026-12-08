import { describe, expect, test } from "bun:test";

import { analyzeCases } from "./cases";
import { candidates, compile, scan, vendorFile, walk, VENDOR_MODULES } from "./analyze";

const reader = (files: Record<string, string>) => (path: string) =>
  Object.hasOwn(files, path) ? files[path] : undefined;

describe("what compiled code needs", () => {
  test("literal calls only, each once, in order", () => {
    const code = [
      'var a = require("a"); require(\'b\'); require(`c`); require("a");',
      "x.require('method'); y?.require('optional'); require(`d${1}`); require(name); require('e', 2);",
      "// require('comment')",
      "const s = \"require('string')\"; const r = /require\\('regexp'\\)/; const t = `require('template')`;",
    ].join("\n");
    expect(scan(code)).toEqual({ specifiers: ["a", "b", "c"], importMetaLine: undefined });
  });

  test("of compiled TSX: types gone, JSX is the automatic runtime", () => {
    const code = compile(
      "index.tsx",
      [
        'import type { A } from "type-only"',
        'import { B } from "used-as-type-only"',
        'export type { C } from "type-export"',
        'import "./side-effect"',
        'export * from "./star"',
        'export { d } from "./named"',
        'const lazy = () => import("./lazy")',
        "export default function X(p: B) { return <div {...p} /> }",
      ].join("\n"),
    );
    expect(scan(code).specifiers.sort()).toEqual(
      ["./lazy", "./named", "./side-effect", "./star", "react/jsx-runtime"].sort(),
    );
  });

  test("a .ts file has no JSX, so a type assertion compiles", () => {
    expect(() => compile("a.ts", "const x = <number>(y as unknown)")).not.toThrow();
  });
});

describe("candidates", () => {
  const extensions = [".tsx", ".ts", ".jsx", ".js"];
  const index = (dir: string) => extensions.map((e) => `${dir}index${e}`);

  test.each([
    ["index.tsx", "./a", [...extensions.map((e) => `a${e}`), ...index("a/")]],
    ["index.tsx", "./a.ts", ["a.ts"]],
    ["index.tsx", "./chart.config", [...extensions.map((e) => `chart.config${e}`), ...index("chart.config/")]],
    ["lib/a.tsx", "../b.js", ["b.js"]],
    ["lib/a.tsx", "..", index("")],
    ["lib/a.tsx", ".", index("lib/")],
    ["index.tsx", "./lib/", index("lib/")],
  ])("%s imports %s", (from, specifier, want) => {
    expect(candidates(from, specifier)).toEqual(want);
  });

  test.each([
    ["index.tsx", "../a"],
    ["lib/a.tsx", "../../a"],
    ["index.tsx", "./lib/../../a"],
    ["index.tsx", ".."],
  ])("%s imports %s, which is outside", (from, specifier) => {
    expect(candidates(from, specifier)).toBeNull();
  });
});

describe("walk", () => {
  test.each(analyzeCases)("$name", async ({ files, entry = "index.tsx", want }) => {
    const graph = await walk(entry, reader(files));
    expect(graph.problems.map((p) => [p.kind, p.file, p.specifier ?? p.line])).toEqual(want.problems);
    if (want.files) expect(graph.files).toEqual(want.files);
    if (want.bare) expect(graph.bare).toEqual(want.bare);
  });

  test.each([
    ["node:fs", "not available in the browser"],
    ["fs/promises", "not available in the browser"],
    ["path", "not available in the browser"],
    ["@types/react", "import type"],
    ["lucide-react/dynamic", 'package root, "lucide-react"'],
    ["recharts/lib/chart/LineChart", 'package root, "recharts"'],
    ["react-dom/server", "vendored subpaths"],
    ["react/jsx-dev-runtime", "vendored subpaths"],
    ["dayjs", `Available modules: ${VENDOR_MODULES.join(", ")}.`],
    ["@scope/pkg", "not vendored"],
    ["https://esm.sh/dayjs", "not vendored"],
    ["/abs/file.ts", "not vendored"],
    ["some-lib/dist/style.css", "Only .tsx, .ts, .jsx and .js"],
    ["./style.css", "Only .tsx, .ts, .jsx and .js"],
    ["./logo.PNG", "Only .tsx, .ts, .jsx and .js"],
    ["./data.json", "Only .tsx, .ts, .jsx and .js"],
  ])("hint for %s", async (specifier, hint) => {
    const graph = await walk("index.tsx", reader({ "index.tsx": `import "${specifier}"`, "style.css": "a{}" }));
    expect(graph.problems).toHaveLength(1);
    expect(graph.problems[0]!.kind).toBe("unsupported-import");
    expect(graph.problems[0]!.hint).toContain(hint);
  });

  test("every problem has a message and a hint", async () => {
    for (const { files, entry = "index.tsx" } of analyzeCases) {
      for (const problem of (await walk(entry, reader(files))).problems) {
        expect(problem.message).not.toBe("");
        expect(problem.hint).not.toBe("");
      }
    }
  });

  test("asks for each path once, and a cycle ends", async () => {
    const asked: string[] = [];
    const files: Record<string, string> = {
      "index.tsx": 'import "./a"; import "./b"',
      "a.ts": 'import "./b"; import "./index"',
      "b.ts": 'import "./a"',
    };
    const graph = await walk("index.tsx", async (path) => {
      asked.push(path);
      return files[path];
    });
    expect(graph.problems).toEqual([]);
    expect(graph.files).toEqual(["index.tsx", "a.ts", "b.ts"]);
    expect(asked).toEqual([...new Set(asked)]);
    expect(graph.modules.get("a.ts")!.deps.get("./index")).toEqual({ type: "module", path: "index.tsx" });
  });

  test("a syntax error says where", async () => {
    const graph = await walk("index.tsx", reader({ "index.tsx": "const a = 1\nfunction (\n" }));
    expect(graph.problems[0]).toMatchObject({ kind: "syntax", line: 2 });
    expect(graph.problems[0]!.message).toBe("syntax error at line 2: Unexpected token");
  });
});

test("vendor files", () => {
  expect(VENDOR_MODULES.map(vendorFile)).toEqual(["react.js", "react.js", "react.js", "react.js", "lucide-react.js", "recharts.js"]);
});
