// Static checks of ccweb's own frontend source (docs/ccweb/02-security.md WR10).
// The shared source, ccviewer/frontend/src, is held to R3 and R7 by ccviewer's
// own security.test.ts. This holds ccweb's files to the same list of forbidden
// things, read from that file so that it is written down once, with two
// exceptions that are exact:
//   - tabs.ts has the one tab opener (D6), written exactly as ALLOWED_OPEN;
//   - events.ts has one BroadcastChannel and its one onmessage handler.
// The bundle itself is scanned by make ccweb-web (scan.ts).

import { describe, expect, test } from "bun:test";
import { readdirSync, readFileSync } from "node:fs";
import { join, relative, resolve } from "node:path";

const frontend = resolve(import.meta.dir, "..");
const sources = join(frontend, "src");
const viewerScan = resolve(frontend, "../../ccviewer/frontend/src/lib/security.test.ts");

/** The one window.open of ccweb (WR10). */
export const ALLOWED_OPEN = 'window.open(path, "_blank", "noopener,noreferrer")';

// The "forbidden" list of ccviewer's scan, one entry per line.
function forbiddenList(scan = readFileSync(viewerScan, "utf8")): [string, RegExp][] {
  const list = /^const forbidden\b[^\n]*= \[\n([\s\S]*?)\n\];$/m.exec(scan)?.[1];
  if (list === undefined) throw new Error('ccviewer security.test.ts: no "forbidden" list found');
  return [...list.matchAll(/^\s*\["([^"]*)", \/(.+)\/([a-z]*)\],$/gm)].map((entry) => [entry[1]!, new RegExp(entry[2]!, entry[3])]);
}

const forbidden = forbiddenList();

function uses(code: string, except: string[] = []): string[] {
  return forbidden.filter(([name, pattern]) => !except.includes(name) && pattern.test(code)).map(([name]) => name);
}

const isCode = (path: string) => /\.(ts|tsx|js|jsx|mjs)$/.test(path) && !/\.test\.tsx?$/.test(path);

function walk(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    return entry.isDirectory() ? walk(path) : isCode(path) ? [path] : [];
  });
}

const count = (code: string, text: string) => code.split(text).length - 1;

/** What a file of ccweb's source does that the shared list forbids. */
function problems(name: string, code: string): string[] {
  if (name === "tabs.ts") {
    if (count(code, ALLOWED_OPEN) !== 1) return [`tabs.ts must hold ${ALLOWED_OPEN} exactly once`];
    return uses(code.replace(ALLOWED_OPEN, ""));
  }
  if (name === "events.ts") {
    const found: string[] = [];
    if (count(code, "new BroadcastChannel(") !== 1) found.push("events.ts must open exactly one BroadcastChannel");
    if (count(code, "onmessage") !== 1) found.push("events.ts must have exactly one onmessage handler");
    return [...found, ...uses(code, ["onmessage"])];
  }
  return uses(code);
}

describe("WR10 ccweb's own source", () => {
  const files = walk(sources);
  const names = files.map((file) => relative(sources, file));

  test("the source is what is scanned", () => {
    expect(forbidden.length).toBeGreaterThanOrEqual(14);
    expect(forbidden.map(([name]) => name)).toEqual(
      expect.arrayContaining(["eval", "innerHTML", "window.open", "target=_blank", "a message listener", "onmessage"]),
    );
    for (const name of ["runtime.ts", "rpc.ts", "events.ts", "client.ts", "tabs.ts", "route.ts", "frames.ts"]) {
      expect(names).toContain(name);
    }
  });

  test("no file turns a string into code or markup, listens for messages or opens a window, beyond the two exceptions", () => {
    const found = files.flatMap((file) =>
      problems(relative(sources, file), readFileSync(file, "utf8")).map((problem) => `${relative(frontend, file)}: ${problem}`),
    );
    expect(found).toEqual([]);
  });

  test("the tab opener is in tabs.ts and nowhere else", () => {
    for (const file of files) {
      const name = relative(sources, file);
      expect([name, count(readFileSync(file, "utf8"), ALLOWED_OPEN)]).toEqual([name, name === "tabs.ts" ? 1 : 0]);
    }
  });

  test("no file makes a blob: or data: page, or a frame", () => {
    for (const file of files) {
      const code = readFileSync(file, "utf8");
      expect([relative(sources, file), /\bcreateObjectURL\b|\bblob:(?!\s)|\bdata:text\/html|<iframe|createElement\(\s*["'`]iframe/i.test(code)]).toEqual([
        relative(sources, file),
        false,
      ]);
    }
  });

  test("the MyGo runtime is only imported for its types", () => {
    for (const file of files) {
      const code = readFileSync(file, "utf8");
      for (const [statement] of code.matchAll(/^.*from\s+["']mygo-runtime["'].*$/gm)) {
        expect([relative(sources, file), statement.startsWith("import type ")]).toEqual([relative(sources, file), true]);
      }
      expect(code).not.toMatch(/window\.mygo|webkit\.messageHandlers/);
    }
  });

  test("the check can fail", () => {
    for (const code of [
      "el.innerHTML = x",
      "eval(x)",
      "window.open(url)",
      'window.open(path, "_blank")',
      'globalThis.open(path, "_self")',
      'a.target = "_blank"',
      'window.addEventListener("message", f)',
      "w.onmessage = f",
    ]) {
      expect([code, problems("other.ts", code)]).not.toEqual([code, []]);
    }
    // tabs.ts: the exact call once; a second call, a changed one or none fail.
    expect(problems("tabs.ts", `${ALLOWED_OPEN};`)).toEqual([]);
    expect(problems("tabs.ts", `${ALLOWED_OPEN}; ${ALLOWED_OPEN};`)).not.toEqual([]);
    expect(problems("tabs.ts", 'window.open(path, "_blank", "noopener");')).not.toEqual([]);
    expect(problems("tabs.ts", `${ALLOWED_OPEN}; window.open(other);`)).not.toEqual([]);
    expect(problems("tabs.ts", "export {};")).not.toEqual([]);
    // events.ts: one channel and one onmessage; other message listeners fail.
    const channel = "const c = new BroadcastChannel(N); c.onmessage = f;";
    expect(problems("events.ts", channel)).toEqual([]);
    expect(problems("events.ts", `${channel} w.onmessage = g;`)).not.toEqual([]);
    expect(problems("events.ts", `${channel} window.addEventListener("message", g);`)).not.toEqual([]);
    expect(problems("events.ts", "c.onmessage = f;")).not.toEqual([]);
    // the exemptions are for those files only
    expect(problems("other.ts", ALLOWED_OPEN)).not.toEqual([]);
    expect(problems("other.ts", channel)).not.toEqual([]);
  });
});

describe("ccweb's index.html", () => {
  const page = readFileSync(join(frontend, "index.html"), "utf8");

  test("has no policy meta (the policy is a header, WR6), no inline script, no handler", () => {
    expect(page).not.toMatch(/http-equiv/i);
    for (const [, attributes, body] of page.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/g)) {
      expect(attributes).toContain("src=");
      expect(body!.trim()).toBe("");
    }
    expect(page).not.toMatch(/\son[a-z]+\s*=/i);
    expect(page).not.toMatch(/<iframe|<style|<img/i);
  });

  test("loads the bundle by absolute path and keeps ccviewer's title", () => {
    expect(page).toContain('<link rel="stylesheet" href="/main.css" />');
    expect(page).toContain('<script type="module" src="/main.js"></script>');
    expect(page).toContain("<title>CC Viewer</title>");
    expect(page).toContain('<div id="root"></div>');
  });
});
