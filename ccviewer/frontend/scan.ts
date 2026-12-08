// Scans the built pages for code made out of strings (make web,
// docs/plan/04-security.md R7). The source scan reads the app's own sources only,
// so this is the one check of what is bundled into them.
//
// The patterns are those of the source scan, read from
// src/lib/security.test.ts: they are written down once. A pattern that cannot be
// read there fails the build.

import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

// The entries of the source scan's "forbidden" list that make code of a string,
// by name.
export const CODE_FROM_STRINGS = ["eval", "new Function", "a timer given a string"];

const SOURCE_SCAN = join(import.meta.dir, "src", "lib", "security.test.ts");

export function patterns(sourceScan = readFileSync(SOURCE_SCAN, "utf8")): [string, RegExp][] {
  const list = /^const forbidden\b[^\n]*= \[\n([\s\S]*?)\n\];$/m.exec(sourceScan)?.[1];
  if (list === undefined) throw new Error('security.test.ts: no "forbidden" list found');
  return CODE_FROM_STRINGS.map((name) => {
    // One line each: ["name", /pattern/flags],
    const entries = [...list.matchAll(/^\s*\["([^"]*)", \/(.+)\/([a-z]*)\],$/gm)].filter((entry) => entry[1] === name);
    if (entries.length !== 1) {
      throw new Error(`security.test.ts: "forbidden" holds the pattern "${name}" ${entries.length} times, not once`);
    }
    const [, , source, flags] = entries[0]!;
    return [name, new RegExp(source!, flags)];
  });
}

// What is found in the scripts below dir, one line each. A directory that cannot
// be read, or holds no script, is an error: nothing would have been searched.
export function scan(dir: string): string[] {
  const scripts = readdirSync(dir, { recursive: true, encoding: "utf8" }).filter((name) => /\.[cm]?js$/i.test(name));
  if (scripts.length === 0) throw new Error(`${dir} holds no script`);
  const forbidden = patterns();
  return scripts.sort().flatMap((script) => {
    const code = readFileSync(join(dir, script), "utf8");
    return forbidden.flatMap(([name, pattern]) => {
      const match = pattern.exec(code);
      if (!match) return [];
      const around = code.slice(Math.max(0, match.index - 60), match.index + match[0].length + 60);
      return [`${script}: ${name}, at ${match.index}: ${JSON.stringify(around)}`];
    });
  });
}

if (import.meta.main) {
  const dir = process.argv[2] ?? join(import.meta.dir, "dist");
  const found = scan(dir);
  if (found.length > 0) {
    console.error(`error: code made out of strings in ${dir}:\n${found.join("\n")}`);
    process.exit(1);
  }
}
