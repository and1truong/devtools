// The command line (spec 10 section 2).

import { UsageError } from "./errors";
import { cleanTitle } from "./titles";

export const help = `Usage: make-artifact <index.tsx | folder with index.tsx> [options]

Packages a TSX component into a self-contained folder that can be uploaded at
/artifacts/new.

Options:
  -o, --out <folder>    the output folder (default: <name>-artifact here)
      --zip             also write <output folder>.zip
      --title "<text>"  the page title (default: the "// @title" comment, then
                        the component name, then the folder or file name)
      --no-tailwind     do not run Tailwind in the browser
      --check           only check the imports; write nothing
  -h, --help            print this help

A value is given as the next word or with "=", as in --out=dist.

Exit status: 0 done (also when a build printed warnings), 1 --check found a
problem, 2 bad usage or input refused.
`;

export interface Options {
  input: string;
  out?: string;
  zip: boolean;
  title?: string;
  tailwind: boolean;
  check: boolean;
}

export type Command = { type: "help" } | ({ type: "run" } & Options);

const valued = new Set(["--out", "-o", "--title"]);
const flags = new Set(["--zip", "--no-tailwind", "--check", "--help", "-h"]);

export function parseArgs(argv: readonly string[]): Command {
  const given = new Set<string>();
  const values = new Map<string, string>();
  const positional: string[] = [];
  for (let i = 0; i < argv.length; i++) {
    const word = argv[i]!;
    if (!word.startsWith("-") || word === "-") {
      positional.push(word);
      continue;
    }
    const equals = word.indexOf("=");
    const name = equals < 0 ? word : word.slice(0, equals);
    if (flags.has(name)) {
      if (equals >= 0) throw new UsageError(`${name} takes no value`);
      if (name === "--help" || name === "-h") return { type: "help" };
      given.add(name);
      continue;
    }
    if (!valued.has(name)) throw new UsageError(`unknown option ${name}`);
    let value = equals < 0 ? undefined : word.slice(equals + 1);
    if (value === undefined) {
      const next = argv[i + 1];
      // "--out --zip" has no folder. A value that starts with "-" is joined.
      if (next !== undefined && !next.startsWith("-")) {
        value = next;
        i++;
      }
    }
    // An empty title is an answer of its own, below.
    if (value === undefined || (value === "" && name !== "--title")) throw new UsageError(`${name} needs a value`);
    values.set(name === "-o" ? "--out" : name, value);
  }
  if (positional.length > 1) throw new UsageError(`one input only, not also "${positional[1]}"`);
  const input = positional[0];
  if (!input) throw new UsageError("missing input");

  const out = values.get("--out");
  const zip = given.has("--zip");
  const check = given.has("--check");
  if (check && (out !== undefined || zip)) throw new UsageError("--check writes nothing: it takes no --out or --zip");
  const title = values.get("--title");
  if (title !== undefined && cleanTitle(title) === "") throw new UsageError("--title is empty");
  return { type: "run", input, out, zip, title, tailwind: !given.has("--no-tailwind"), check };
}
