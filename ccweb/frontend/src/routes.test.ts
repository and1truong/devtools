// WR16 (docs/ccweb/02-security.md): no app route performs a mutating call on
// load. A GET to the app is a navigation a hostile page can cause (a link, a
// window), so showing a route must never change anything.
//
// What this checks, and what it cannot (the project has no DOM and no new
// dependency may be added, so no screen can be mounted here):
//   1. The client of both apps, mygo.ts, is read with a fake `mygo-runtime`:
//      importing it calls nothing, and every bound method is classified below
//      as reading or mutating, so a new method fails this test until someone
//      says which it is.
//   2. Every route of ccviewer/testdata/routes.json parses with the shared,
//      pure router without touching that fake runtime.
//   3. In the shared source (ccviewer/frontend/src), no mutating method is
//      called at the top level of a module, inside a hook that runs while a
//      screen mounts (useEffect, useLayoutEffect, useInsertionEffect, useMemo,
//      useState, useReducer, useSyncExternalStore), or inside a helper that the
//      body of such a hook calls by name. A call in an event handler is a call
//      the user made.
// The scan is textual (comments and string contents are blanked, braces are
// matched), not a parser: a helper reached through a prop or a chain of
// helpers is out of its reach. That is why the screens that mount are read
// once more by hand in the review of this slice.

import { describe, expect, mock, test } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join, relative, resolve } from "node:path";

const viewer = resolve(import.meta.dir, "../../../ccviewer");
const sources = join(viewer, "frontend/src");

/** What each bound method does. Mutating ones change data or the machine. */
const READS = [
  "AppInfo.Get", "AppInfo.ArtifactURL", "AppInfo.ArtifactURLs",
  "Sessions.Block", "Sessions.Detail", "Sessions.Entries", "Sessions.List", "Sessions.Message", "Sessions.MessageText",
  "Sessions.Subagent", "Sessions.ToolCall", "Sessions.ToolInput",
  "Projects.List", "Tags.List",
  "Insights.Get", "Insights.Running", "Insights.RunningAll", "Insights.Status",
  "Artifacts.Get", "Artifacts.Inspect", "Artifacts.List", "Artifacts.ListTrash", "Artifacts.Source",
];
const MUTATING = [
  // The machine: a command, the clipboard, a window or tab, a file dialog.
  "AppInfo.CopyText", "AppInfo.OpenExternal", "AppInfo.OpenWindow", "Artifacts.OpenWindow", "Artifacts.PickFiles",
  // Data.
  "Sessions.Rename", "Sessions.Trash",
  "Projects.Delete", "Projects.Merge", "Projects.Rename", "Projects.SetSessionProject",
  "Tags.Rename", "Tags.SetSessionTags",
  "Insights.ApplySuggestion", "Insights.Cancel", "Insights.Create", "Insights.Delete", "Insights.DismissSuggestion",
  "Artifacts.Create", "Artifacts.Delete", "Artifacts.Release", "Artifacts.Restore", "Artifacts.Trash", "Artifacts.Update",
];

const camel = (name: string) => name.replace(/\.([A-Z])/, (_, c: string) => "." + c.toLowerCase());
const mutatingCalls = new RegExp(`\\b(${MUTATING.map((name) => camel(name).replace(".", "\\.")).join("|")})\\b`, "g");

describe("WR16 the client", () => {
  // The fake runtime: bind returns a function that records that it was called.
  const bound: string[] = [];
  const called: string[] = [];
  mock.module("mygo-runtime", () => ({
    bind: (name: string) => {
      bound.push(name);
      const call = () => {
        called.push(name);
        return Promise.resolve(undefined);
      };
      call.with = () => call;
      return call;
    },
    event: () => ({ on: () => () => {} }),
    onFileDrop: () => () => {},
  }));

  test("importing mygo.ts calls nothing, and every method is classified", async () => {
    await import("../../../ccviewer/frontend/src/mygo.ts");
    expect(called).toEqual([]);
    expect([...bound].sort()).toEqual([...READS, ...MUTATING].sort());
    expect(new Set(READS).size + new Set(MUTATING).size).toBe(READS.length + MUTATING.length);
  });

  test("every route parses without the runtime", async () => {
    const { parseRoute } = await import("../../../ccviewer/frontend/src/lib/router.ts");
    const samples: { path: string }[] = JSON.parse(readFileSync(join(viewer, "testdata/routes.json"), "utf8"));
    expect(samples.length).toBeGreaterThan(10);
    for (const { path } of samples) {
      const url = new URL(path, "http://app.invalid");
      expect(parseRoute(url.pathname, url.search)).toBeDefined();
    }
    expect(called).toEqual([]);
  });
});

// ---- the textual scan ----

/** The code with comments and the inside of strings and templates blanked, same length. */
function blank(code: string): string {
  const out = code.split("");
  const fill = (from: number, to: number) => {
    for (let k = from; k < to; k++) if (out[k] !== "\n") out[k] = " ";
  };
  let i = 0;
  while (i < code.length) {
    const c = code[i]!;
    const next = code[i + 1];
    if (c === "/" && next === "/") {
      const end = code.indexOf("\n", i);
      fill(i, end < 0 ? code.length : end);
      i = end < 0 ? code.length : end;
    } else if (c === "/" && next === "*") {
      const end = code.indexOf("*/", i + 2);
      fill(i, end < 0 ? code.length : end + 2);
      i = end < 0 ? code.length : end + 2;
    } else if (c === '"' || c === "'" || c === "`") {
      let j = i + 1;
      while (j < code.length && code[j] !== c) {
        if (code[j] === "\\") j++;
        else if (c !== "`" && code[j] === "\n") break;
        j++;
      }
      fill(i + 1, j);
      i = j + 1;
    } else {
      i++;
    }
  }
  return out.join("");
}

/** The index of the bracket that closes the one at `open`, or -1. */
function matching(code: string, open: number): number {
  const pairs: Record<string, string> = { "(": ")", "{": "}", "[": "]" };
  let depth = 0;
  for (let i = open; i < code.length; i++) {
    const c = code[i]!;
    if (c === "(" || c === "{" || c === "[") depth++;
    else if (c === ")" || c === "}" || c === "]") {
      depth--;
      if (depth === 0) return pairs[code[open]!] === c ? i : -1;
    }
  }
  return -1;
}

interface Range {
  name?: string;
  from: number;
  to: number;
}

const HOOKS = /\b(useEffect|useLayoutEffect|useInsertionEffect|useMemo|useState|useReducer|useSyncExternalStore)\s*\(/g;
const FUNCTION = /\b(?:async\s+)?function\s+(\w+)\s*(?:<[^>(]*>)?\s*\(/g;
const ARROW = /\b(?:const|let)\s+(\w+)\s*(?::[^=]+)?=\s*(?:useCallback\(\s*)?(?:async\s*)?(?:\([^)]*\)|\w+)\s*(?::\s*[\w<>\[\]| ]+)?=>/g;

/** The ranges of the hooks that run while a screen mounts. */
function mountRanges(code: string): Range[] {
  const found: Range[] = [];
  for (const m of code.matchAll(HOOKS)) {
    const open = m.index + m[0].length - 1;
    const close = matching(code, open);
    if (close > 0) found.push({ from: open, to: close });
  }
  return found;
}

/** The named functions of the file, with the extent of their bodies. */
function functions(code: string): Range[] {
  const found: Range[] = [];
  for (const m of code.matchAll(FUNCTION)) {
    const params = m.index + m[0].length - 1;
    const closeParams = matching(code, params);
    const body = closeParams < 0 ? -1 : code.indexOf("{", closeParams);
    const close = body < 0 ? -1 : matching(code, body);
    if (close > 0) found.push({ name: m[1], from: body, to: close });
  }
  for (const m of code.matchAll(ARROW)) {
    let start = m.index + m[0].length;
    while (/\s/.test(code[start] ?? "")) start++;
    if (code[start] === "{") {
      const close = matching(code, start);
      if (close > 0) found.push({ name: m[1], from: start, to: close });
    } else {
      // An expression body, up to the end of the statement.
      let end = start;
      let depth = 0;
      for (; end < code.length; end++) {
        const c = code[end]!;
        if ("({[".includes(c)) depth++;
        else if (")}]".includes(c)) {
          if (--depth < 0) break;
        } else if (c === ";" && depth === 0) break;
      }
      found.push({ name: m[1], from: start, to: end });
    }
  }
  return found;
}

const isSource = (name: string) => /\.(ts|tsx)$/.test(name) && !/\.test\.tsx?$/.test(name) && name !== "mygo.ts" && !name.endsWith(".d.ts");

function walk(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    return entry.isDirectory() ? walk(path) : isSource(entry.name) ? [path] : [];
  });
}

/** Every mutating call site of a file: its index. */
const callSites = (code: string) => [...code.matchAll(mutatingCalls)].map((m) => m.index);

/** The innermost named function around each mutating call: a helper that mutates. */
function mutatingHelpers(code: string): Set<string> {
  const names = new Set<string>();
  const fns = functions(code);
  for (const index of callSites(code)) {
    const inner = fns.filter((f) => f.from <= index && index <= f.to).sort((a, b) => a.to - a.from - (b.to - b.from))[0];
    if (inner?.name) names.add(inner.name);
  }
  return names;
}

/**
 * Calls that sit in a mount hook's text and are made by an event handler that
 * the hook installs, not while the screen mounts. Each one is read and
 * justified here; a new one is a new decision.
 */
const HANDLERS_IN_HOOKS: Record<string, string[]> = {
  // useLinks: the click listener of the document.
  "app/Shell.tsx": ["AppInfo.openWindow", "AppInfo.openExternal"],
  // Document: openFile is the handler of a link in the rendered Markdown.
  "app/artifacts/MarkdownView.tsx": ["Artifacts.openWindow"],
};

/** What a file does while its screen mounts that it must not. */
function mountProblems(name: string, code: string, exported: Set<string>): string[] {
  const found: string[] = [];
  const fns = functions(code);
  for (const index of callSites(code)) {
    if (!fns.some((f) => f.from <= index && index <= f.to)) found.push(`${name}: a call at the top level of the module`);
  }
  const helpers = new Set([...exported, ...mutatingHelpers(code)]);
  const allowed = HANDLERS_IN_HOOKS[name] ?? [];
  for (const hook of mountRanges(code)) {
    const body = code.slice(hook.from, hook.to + 1);
    for (const m of body.matchAll(mutatingCalls)) {
      if (!allowed.includes(m[0])) found.push(`${name}: ${m[0]} inside a mount hook`);
    }
    for (const helper of helpers) {
      if (new RegExp(`(?<![.\\w])${helper}\\s*\\(`).test(body)) found.push(`${name}: a mount hook calls ${helper}, which mutates`);
    }
  }
  return found;
}

describe("WR16 the scan itself", () => {
  const problems = (code: string, exported = new Set<string>()) => mountProblems("x.tsx", blank(code), exported);

  test("it sees what it is meant to see", () => {
    expect(problems("function A(){ useEffect(() => { Sessions.rename(a, b); }, []); }")).toEqual(["x.tsx: Sessions.rename inside a mount hook"]);
    expect(problems("function A(){ useMemo(() => Projects.delete(x), []); }")).toEqual(["x.tsx: Projects.delete inside a mount hook"]);
    expect(problems("Tags.rename(a, b);")).toEqual(["x.tsx: a call at the top level of the module"]);
    const mounts = ["x.tsx: a mount hook calls save, which mutates"];
    expect(problems("function A(){ const save = async () => { await Sessions.trash(f); };\n useEffect(() => { save(); }, []); }")).toEqual(mounts);
    expect(
      problems("function A(){ const save = useCallback(async () => { await Sessions.trash(f); }, []);\n useLayoutEffect(() => { save(); }, []); }"),
    ).toEqual(mounts);
    expect(problems("function A(){ useEffect(() => { save(); }, []); }", new Set(["save"]))).toEqual(mounts);
    // What is fine: a handler, a read in an effect, text that only mentions a call.
    expect(
      problems(
        "function A(){ useEffect(() => { Sessions.list(); /* Sessions.trash(x) */ const s = 'Sessions.trash(x)'; }, []);\n const go = () => Sessions.trash(f); return <b onClick={go} />; }",
      ),
    ).toEqual([]);
  });
});

describe("WR16 the shared source", () => {
  const files = walk(sources);
  const codes = new Map(files.map((file) => [file, blank(readFileSync(file, "utf8"))]));

  // A hook may call a helper of another file: those that are exported.
  const exported = new Set<string>();
  for (const code of codes.values()) {
    for (const name of mutatingHelpers(code)) {
      if (new RegExp(`\\bexport\\s+(?:async\\s+)?(?:function|const|let)\\s+${name}\\b`).test(code)) exported.add(name);
    }
  }

  test("the source is what is scanned", () => {
    expect(files.length).toBeGreaterThan(40);
    const names = files.map((file) => relative(sources, file));
    expect(names).toEqual(expect.arrayContaining(["app/Shell.tsx", "app/session/SessionPage.tsx", "app/artifacts/ViewerPage.tsx"]));
    // The scan finds the handlers it is about.
    expect([...codes.values()].reduce((n, code) => n + mutatingHelpers(code).size, 0)).toBeGreaterThan(8);
    expect([...codes.values()].reduce((n, code) => n + callSites(code).length, 0)).toBeGreaterThan(25);
    expect(exported.size).toBeGreaterThan(0);
    // The exceptions still exist: a stale one is removed.
    for (const [file, methods] of Object.entries(HANDLERS_IN_HOOKS)) {
      const text = codes.get(join(sources, file));
      expect(text).toBeDefined();
      for (const method of methods) expect(text!).toContain(method);
    }
  });

  test("no mutating call runs while a route mounts", () => {
    const found = [...codes].flatMap(([file, code]) => mountProblems(relative(sources, file), code, exported));
    expect(found).toEqual([]);
  });
});
