// The runtime without a document: it reads and judges a source folder as the
// analysis does, and runs what compiled. The document parts (overlay, mount,
// the observer of class names) need a real webview (slice S20).

import { describe, expect, test } from "bun:test";
import * as React from "react";
import * as jsxRuntime from "react/jsx-runtime";
import { renderToStaticMarkup } from "react-dom/server";

import { CompileError, walk } from "../../../tools/tsx-artifact/analyze";
import { analyzeCases } from "../../../tools/tsx-artifact/cases";
import { createTailwind } from "../entries/tailwind";
import { classCandidates } from "./classes";
import {
  codeFrame,
  entryPath,
  fetchReader,
  noComponentMessage,
  packageModule,
  pickComponent,
  problemReport,
  runModules,
} from "./loader";

const root = new URL("artifact://h0123456789abcdef/a/report/");

// A server holding the files of one artifact.
function server(files: Record<string, string>, asked: string[] = []) {
  return fetchReader(root, async (url, init) => {
    expect(init.cache).toBe("no-cache");
    expect(url.href.startsWith(root.href)).toBe(true);
    const path = decodeURIComponent(url.href.slice(root.href.length));
    asked.push(url.href.slice(root.href.length));
    return Object.hasOwn(files, path) ? new Response(files[path]) : new Response("no", { status: 404 });
  });
}

const packages = new Map<string, unknown>([
  ["react", packageModule("react", React)],
  ["react/jsx-runtime", packageModule("react/jsx-runtime", jsxRuntime)],
  ["lucide-react", packageModule("lucide-react", { Camera: () => React.createElement("svg") })],
]);

async function run(files: Record<string, string>) {
  const graph = await walk("index.tsx", server(files));
  expect(graph.problems).toEqual([]);
  return runModules(graph, packages);
}

function html(exports: Record<string, unknown>): string {
  const shown = pickComponent(exports)!;
  return renderToStaticMarkup(
    shown.type === "element" ? (shown.value as React.ReactElement) : React.createElement(shown.value as React.ComponentType),
  );
}

describe("what the browser finds is what the analysis finds", () => {
  test.each(analyzeCases)("$name", async ({ files, entry = "index.tsx", want }) => {
    const graph = await walk(entry, server(files));
    expect(graph.problems.map((p) => [p.kind, p.file, p.specifier ?? p.line])).toEqual(want.problems);
  });
});

describe("reading files", () => {
  test("every segment is encoded, so a name stays a name", async () => {
    const asked: string[] = [];
    const graph = await walk(
      "index.tsx",
      server({ "index.tsx": 'import "./my charts/a#1?x"', "my charts/a#1?x.tsx": "" }, asked),
    );
    expect(graph.problems).toEqual([]);
    expect(asked).toContain("my%20charts/a%231%3Fx.tsx");
  });

  test("another failure than 404 is an error", async () => {
    const read = fetchReader(root, async () => new Response("", { status: 503 }));
    await expect(Promise.resolve(read("index.tsx"))).rejects.toThrow("cannot load index.tsx: HTTP 503");
  });

  test.each([
    ["", "index.tsx"],
    ["./index.tsx", "index.tsx"],
    ["dashboard.tsx", "dashboard.tsx"],
    ["./my%20report%23.tsx", "my report#.tsx"],
  ])("the entry of %j", (content, want) => {
    expect(entryPath(content)).toBe(want);
  });

  test.each(["..", "../x.tsx", "a/%2e%2e/x.tsx", "a%2Fb.tsx", "./"])("%j is no entry", (content) => {
    expect(() => entryPath(content)).toThrow("bad entry");
  });
});

describe("running", () => {
  test("types, JSX, React, a default import and relative modules", async () => {
    const exports = await run({
      "index.tsx": [
        'import React, { useState } from "react"',
        'import { Camera } from "lucide-react"',
        'import * as format from "./lib"',
        "type Props = { n?: number }",
        "export default function Report({ n = 2 }: Props) {",
        "  const [count] = useState(n)",
        "  return <React.Fragment><Camera />{format.twice(count)}</React.Fragment>",
        "}",
      ].join("\n"),
      "lib/index.ts": "export const twice = (n: number): number => n * 2",
    });
    expect(html(exports)).toBe("<svg></svg>4");
  });

  test("a cycle ends, with what was exported so far", async () => {
    const exports = await run({
      "index.tsx": 'import { b } from "./b"\nexport const a = "a"\nexport default () => <p>{b()}</p>',
      "b.ts": 'import { a } from "./index"\nexport const b = () => a + "b"',
    });
    expect(html(exports)).toBe("<p>ab</p>");
  });

  test("each module runs once", async () => {
    const exports = await run({
      "index.tsx": 'import a from "./a"\nimport b from "./b"\nexport default () => <p>{String(a === b)}</p>',
      "a.ts": 'import s from "./shared"\nexport default s',
      "b.ts": 'import s from "./shared"\nexport default s',
      "shared.ts": "export default {}",
    });
    expect(html(exports)).toBe("<p>true</p>");
  });

  test("a dynamic import is loaded ahead", async () => {
    const exports = await run({
      "index.tsx": 'export const later = () => import("./later")',
      "later.ts": "export const x = 1",
    });
    expect((await (exports.later as () => Promise<{ x: number }>)()).x).toBe(1);
  });

  test("a require made of parts is not loaded", async () => {
    await expect(run({ "index.tsx": 'const n = "./a"\nrequire(n)', "a.ts": "" })).rejects.toThrow('Cannot load "./a"');
  });

  test("what the compiler lets through and the engine does not", async () => {
    await expect(run({ "index.tsx": "const a = 1\nconst a = 2" })).rejects.toThrow(CompileError);
  });

  test("a name that a library does not have", async () => {
    const exports = await run({
      "index.tsx": 'import { Nope } from "lucide-react"\nexport default () => <Nope />',
    });
    expect(() => html(exports)).toThrow('"lucide-react" has no export named "Nope".');
    const withDefault = await run({
      "index.tsx": 'import Icons from "lucide-react"\nexport default () => <p>{String(Icons)}</p>',
    });
    expect(() => html(withDefault)).toThrow('"lucide-react" has no default export');
  });

  test("a whole library, and one re-exported", async () => {
    const exports = await run({
      "index.tsx": 'import * as All from "./icons"\nexport default () => <All.Camera />',
      "icons.ts": 'export * from "lucide-react"',
    });
    expect(html(exports)).toBe("<svg></svg>");
  });
});

describe("what is shown", () => {
  test.each([
    ["the default export", "export default () => <p>default</p>\nexport const App = () => <p>app</p>", "<p>default</p>"],
    ["then App", "export const Other = () => <p>other</p>\nexport const App = () => <p>app</p>", "<p>app</p>"],
    [
      "then the first function with a capital",
      "export const helper = () => 1\nexport const LIMIT = 3\nexport function Chart() { return <p>chart</p> }",
      "<p>chart</p>",
    ],
    ["an element", "export default <p>element</p>", "<p>element</p>"],
    ["a class", 'import React from "react"\nexport default class A extends React.Component { render() { return <p>class</p> } }', "<p>class</p>"],
    ["a memo", 'import { memo } from "react"\nexport default memo(() => <p>memo</p>)', "<p>memo</p>"],
    ["not a default that is data", "export default { a: 1 }\nexport const App = () => <p>app</p>", "<p>app</p>"],
  ])("%s", async (_, source, want) => {
    expect(html(await run({ "index.tsx": source }))).toBe(want);
  });

  test("nothing", async () => {
    const exports = await run({ "index.tsx": "export const helper = 1\nexport const Title = 'x'" });
    expect(pickComponent(exports)).toBeNull();
    expect(noComponentMessage(exports)).toContain("Exports found: helper, Title");
    expect(noComponentMessage({})).toContain("Exports found: none");
  });
});

describe("overlay text", () => {
  test("a syntax error has a code frame", async () => {
    const source = "const a = 1\nfunction (\nconst b = 2\n";
    const graph = await walk("index.tsx", server({ "index.tsx": source }));
    const report = problemReport(graph.problems[0]!, source);
    expect(report.title).toBe("Syntax error");
    expect(report.message).toContain("> 2 | function (");
  });

  test("the mark is under the column", () => {
    expect(codeFrame("ab\ncd", 2, 2)).toBe("  1 | ab\n> 2 | cd\n    |  ^");
  });

  test.each([
    ['import "dayjs"', "Missing package"],
    ['import "./a.css"', "Missing package"],
    ['import "./gone"', "Failed to start"],
    ['import "../up"', "Failed to start"],
  ])("%s", async (source, title) => {
    const graph = await walk("index.tsx", server({ "index.tsx": source }));
    expect(problemReport(graph.problems[0]!).title).toBe(title as "Missing package");
  });
});

describe("Tailwind", () => {
  test("the tokens of a source", () => {
    const found = classCandidates(
      [
        '<div className="p-4 hover:bg-red-500/70 [&>*]:m-2">',
        "<p className={`w-[13px] ${on ? 'font-bold' : \"italic\"}`} />",
        "<i className=\"content-['x'] data-[state=open]:flex\" />",
        "cn({ underline: true })",
      ].join("\n"),
    );
    for (const name of [
      "p-4",
      "hover:bg-red-500/70",
      "[&>*]:m-2",
      "w-[13px]",
      "font-bold",
      "italic",
      "content-['x']",
      "data-[state=open]:flex",
      "underline",
    ]) {
      expect(found).toContain(name);
    }
  });

  test("compiles with the default theme and a gray border", async () => {
    const compiler = await createTailwind();
    const source = "const [a, b] = x[i]; <div className=\"p-4 border w-[13px] bg-red-500/70\" />";
    const css = compiler.build(classCandidates(source));
    for (const selector of [".p-4", ".border", ".w-\\[13px\\]", ".bg-red-500\\/70"]) expect(css).toContain(selector);
    // gray-200, not the text color.
    expect(css).toMatch(/::file-selector-button \{\s*border-color: oklch\(92\.8% 0\.006 264\.531\)/);
    // A later build keeps the earlier classes.
    expect(compiler.build(["m-1"])).toContain(".p-4");
  });
});
