// What a TSX artifact imports, and what of that is there (spec 10 section 6).
//
// The browser runtime (ccviewer/tsxvendor/runtime), the TSX tool and the create
// form of the app all go through walk(), so that "its result must match the
// result the browser will produce" holds by construction: one compiler with one
// set of options, one way to find the imports and one way to resolve them.
//
// This module only reads source as text. It never runs any of it: the app's own
// page imports it.

import { transform, type Transform } from "sucrase";
import { parse } from "sucrase/dist/esm/parser/index.js";
import { TokenType } from "sucrase/dist/esm/parser/tokenizer/types.js";

/** The packages a TSX artifact may import (spec 10 section 9.1). */
export const VENDOR_MODULES: readonly string[] = [
  "react",
  "react/jsx-runtime",
  "react-dom",
  "react-dom/client",
  "lucide-react",
  "recharts",
];

/** The extensions an import may name, in the order they are tried. */
export const SCRIPT_EXTENSIONS: readonly string[] = [".tsx", ".ts", ".jsx", ".js"];

/** Whether a vendored module is one of those that share the one React copy. */
export function isReactModule(name: string): boolean {
  return name === "react" || name === "react-dom" || name.startsWith("react/") || name.startsWith("react-dom/");
}

/** The vendor file a module is loaded from (spec 10 section 10, steps 3 and 5). */
export function vendorFile(name: string): string {
  return isReactModule(name) ? "react.js" : `${name.replaceAll("/", "-")}.js`;
}

export type ProblemKind = "syntax" | "unsupported-import" | "unresolved" | "outside";

export interface Problem {
  kind: ProblemKind;
  /** The file the problem is in, relative to the source folder. */
  file: string;
  message: string;
  hint: string;
  /** The import, for a problem with one. */
  specifier?: string;
  /** Where a syntax error is, counted from 1. */
  line?: number;
  column?: number;
}

export type Dependency = { type: "package"; name: string } | { type: "module"; path: string };

export interface ModuleNode {
  path: string;
  source: string;
  /** CommonJS: it takes require, module and exports. */
  code: string;
  /** By the string given to require. */
  deps: Map<string, Dependency>;
}

export interface Graph {
  entry: string;
  /** The files that compiled, by path. */
  modules: Map<string, ModuleNode>;
  /** Every file reached, breadth first from the entry. */
  files: string[];
  /** Every package name imported, vendored or not. */
  bare: string[];
  problems: Problem[];
}

/** Returns the text of a file of the source folder, or undefined if there is none. */
export type Read = (path: string) => string | undefined | Promise<string | undefined>;

export class CompileError extends Error {
  readonly line?: number;
  readonly column?: number;
  constructor(message: string, line?: number, column?: number) {
    super(message);
    this.name = "CompileError";
    this.line = line;
    this.column = column;
  }
}

function transformsFor(path: string): Transform[] {
  // JSX is not allowed in .ts, where "<T>x" is a type assertion.
  if (path.endsWith(".ts")) return ["typescript", "imports"];
  if (path.endsWith(".tsx")) return ["typescript", "jsx", "imports"];
  return ["jsx", "imports"];
}

/**
 * Compiles one file to CommonJS: types stripped, JSX turned into automatic
 * runtime calls, imports into require calls. Lines stay where they were.
 */
export function compile(path: string, source: string): string {
  try {
    return transform(source, {
      transforms: transformsFor(path),
      jsxRuntime: "automatic",
      production: true,
      filePath: path,
    }).code;
  } catch (error) {
    const loc = (error as { loc?: { line: number; column: number } }).loc;
    const text = error instanceof Error ? error.message : String(error);
    const message = text.replace(/^Error transforming [^\n]*?: /, "").replace(/ \(\d+:\d+\)$/, "");
    throw new CompileError(message, loc?.line, loc?.column);
  }
}

export interface Scan {
  /**
   * The strings passed to require, in order, each once. A call with anything
   * but one literal string is left alone: it cannot be loaded ahead.
   */
  specifiers: string[];
  /** The line of an "import.meta", which only a real module may hold. */
  importMetaLine?: number;
}

/** What compiled code needs, and what of it cannot run. */
export function scan(code: string): Scan {
  const { tokens } = parse(code, false, false, false);
  const found = new Set<string>();
  const text = (i: number) => code.slice(tokens[i]!.start, tokens[i]!.end);
  const is = (i: number, type: number) => tokens[i]?.type === type;
  let importMetaLine: number | undefined;
  for (let i = 0; i < tokens.length; i++) {
    if (!is(i, TokenType.name)) continue;
    // A property of either name is neither.
    if (is(i - 1, TokenType.dot) || is(i - 1, TokenType.questionDot)) continue;
    // Dynamic imports are require calls by now: "import." is import.meta.
    if (text(i) === "import" && is(i + 1, TokenType.dot)) {
      importMetaLine ??= code.slice(0, tokens[i]!.start).split("\n").length;
    }
    if (text(i) !== "require" || !is(i + 1, TokenType.parenL)) continue;
    if (is(i + 2, TokenType.string) && is(i + 3, TokenType.parenR)) {
      found.add(text(i + 2).slice(1, -1));
    } else if (is(i + 2, TokenType.backQuote) && is(i + 3, TokenType.template) && is(i + 4, TokenType.backQuote) && is(i + 5, TokenType.parenR)) {
      found.add(text(i + 3));
    }
  }
  return { specifiers: [...found], importMetaLine };
}

const nodeBuiltins = new Set(
  (
    "assert async_hooks buffer child_process cluster console constants crypto dgram diagnostics_channel dns domain " +
    "events fs http http2 https inspector module net os path perf_hooks process punycode querystring readline repl " +
    "stream string_decoder sys timers tls trace_events tty url util v8 vm wasi worker_threads zlib"
  ).split(" "),
);

const resourcePattern =
  /\.(css|scss|sass|less|styl|png|jpe?g|gif|svg|webp|avif|bmp|ico|json|md|mdx|txt|csv|tsv|html?|xml|ya?ml|toml|woff2?|ttf|otf|eot|mp3|mp4|webm|wav|ogg|pdf|wasm)$/i;

const resourceHint =
  "Only .tsx, .ts, .jsx and .js files can be imported. Load other resources with fetch, a <link> element or an <img> element.";

// Why a package that is not vendored is not, and what to do about it.
function packageHint(specifier: string): string {
  const [first = ""] = specifier.split("/");
  if (specifier.startsWith("node:") || nodeBuiltins.has(first)) {
    return "Node built-in modules are not available in the browser.";
  }
  if (first === "@types") return "Remove the import, or use import type.";
  const subpath = specifier.length > first.length;
  if (subpath && (first === "lucide-react" || first === "recharts")) {
    return `Import from the package root, "${first}".`;
  }
  if (subpath && (first === "react" || first === "react-dom")) {
    return "Only the vendored subpaths are available: react/jsx-runtime and react-dom/client.";
  }
  if (resourcePattern.test(specifier)) return resourceHint;
  return `This package is not vendored. Available modules: ${VENDOR_MODULES.join(", ")}.`;
}

export function isRelative(specifier: string): boolean {
  return specifier === "." || specifier === ".." || specifier.startsWith("./") || specifier.startsWith("../");
}

/**
 * The files that a relative import of from can mean, in the order they are
 * tried, or null if it leaves the source folder.
 */
export function candidates(from: string, specifier: string): string[] | null {
  const segments = from.split("/").slice(0, -1);
  const parts = specifier.split("/");
  for (const part of parts) {
    if (part === "" || part === ".") continue;
    if (part !== "..") segments.push(part);
    else if (segments.pop() === undefined) return null;
  }
  const base = segments.join("/");
  const index = SCRIPT_EXTENSIONS.map((ext) => (base ? `${base}/index${ext}` : `index${ext}`));
  // "." , ".." and what ends with "/" name a folder.
  const last = parts[parts.length - 1];
  if (!base || last === "" || last === "." || last === "..") return index;
  if (SCRIPT_EXTENSIONS.some((ext) => base.endsWith(ext))) return [base];
  return [...SCRIPT_EXTENSIONS.map((ext) => base + ext), ...index];
}

function syntaxProblem(file: string, error: unknown): Problem {
  const { line, column } = error as CompileError;
  const message = error instanceof Error ? error.message : String(error);
  return {
    kind: "syntax",
    file,
    message: line ? `syntax error at line ${line}: ${message}` : `syntax error: ${message}`,
    hint: "Fix the syntax error.",
    line,
    column,
  };
}

/**
 * Compiles the entry and, breadth first, everything it imports with a relative
 * path. entry and the paths given to read are relative to the source folder and
 * use "/".
 */
export async function walk(entry: string, read: Read): Promise<Graph> {
  const graph: Graph = { entry, modules: new Map(), files: [], bare: [], problems: [] };
  // Every path asked for, found or not, so that none is asked for twice.
  const texts = new Map<string, string | undefined>();
  const textOf = async (path: string) => {
    if (!texts.has(path)) texts.set(path, await read(path));
    return texts.get(path);
  };
  const bare = new Set<string>();

  if ((await textOf(entry)) === undefined) {
    graph.problems.push({
      kind: "unresolved",
      file: entry,
      message: `cannot find "${entry}"`,
      hint: "The entry file is missing.",
      specifier: entry,
    });
    return graph;
  }
  const queue = [entry];
  const queued = new Set(queue);
  // The queue grows while it is walked.
  for (const path of queue) {
    graph.files.push(path);
    const source = texts.get(path)!;
    let code: string;
    let scanned: Scan;
    try {
      code = compile(path, source);
      scanned = scan(code);
    } catch (error) {
      graph.problems.push(syntaxProblem(path, error));
      continue;
    }
    const { specifiers, importMetaLine } = scanned;
    if (importMetaLine !== undefined) {
      graph.problems.push(syntaxProblem(path, new CompileError("import.meta is not available", importMetaLine)));
    }
    const node: ModuleNode = { path, source, code, deps: new Map() };
    graph.modules.set(path, node);
    for (const specifier of specifiers) {
      const problem = (kind: ProblemKind, message: string, hint: string) =>
        graph.problems.push({ kind, file: path, message, hint, specifier });
      if (!isRelative(specifier)) {
        bare.add(specifier);
        if (VENDOR_MODULES.includes(specifier)) {
          node.deps.set(specifier, { type: "package", name: specifier });
        } else {
          problem("unsupported-import", `unsupported import "${specifier}"`, packageHint(specifier));
        }
        continue;
      }
      const tries = candidates(path, specifier);
      if (tries === null) {
        problem("outside", `"${specifier}" is outside the source folder`, "Move the file into the source folder.");
        continue;
      }
      let found: string | undefined;
      for (const candidate of tries) {
        if ((await textOf(candidate)) !== undefined) {
          found = candidate;
          break;
        }
      }
      if (found === undefined) {
        if (resourcePattern.test(specifier)) {
          problem("unsupported-import", `unsupported import "${specifier}"`, resourceHint);
        } else {
          problem("unresolved", `cannot find "${specifier}"`, "Check the path. A folder is imported through its index file.");
        }
        continue;
      }
      node.deps.set(specifier, { type: "module", path: found });
      if (!queued.has(found)) {
        queued.add(found);
        queue.push(found);
      }
    }
  }
  graph.bare = [...bare].sort();
  return graph;
}
