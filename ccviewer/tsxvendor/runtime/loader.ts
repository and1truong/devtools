// The parts of the runtime that need no document: where the files are, how the
// compiled modules run and which export is shown (spec 10 sections 9.2 and 10).

import { CompileError, isReactModule, type Graph, type ModuleNode, type Problem, type Read } from "../../../tools/tsx-artifact/analyze";

export type OverlayTitle =
  | "Syntax error"
  | "Missing package"
  | "No component"
  | "Runtime error"
  | "Unhandled promise rejection"
  | "Render error"
  | "Tailwind failed"
  | "Failed to start";

/** The path of the entry in the artifact, from the artifact-entry meta tag. */
export function entryPath(content: string): string {
  const parts = (content || "./index.tsx")
    .split("/")
    .filter((part) => part !== "" && part !== ".")
    .map(decodeURIComponent);
  if (parts.length === 0 || parts.some((part) => part === ".." || part.includes("/"))) {
    throw new Error(`bad entry: ${content}`);
  }
  return parts.join("/");
}

type Get = (url: URL, init: RequestInit) => Promise<Response>;

/** Reads the files of the artifact whose folder is at root. */
export function fetchReader(root: URL, get: Get = fetch): Read {
  return async (path) => {
    // A path never leaves root: walk() refuses "..", and a segment cannot be
    // one, or hold a "/", "?" or "#", once encoded.
    const url = new URL(path.split("/").map(encodeURIComponent).join("/"), root);
    const response = await get(url, { cache: "no-cache" });
    // Expected while the extensions of an import are tried.
    if (response.status === 404) return undefined;
    if (!response.ok) throw new Error(`cannot load ${path}: HTTP ${response.status}`);
    return await response.text();
  };
}

/** The lines around a syntax error, with a mark under the column. */
export function codeFrame(source: string, line: number, column = 1): string {
  const lines = source.split("\n");
  const first = Math.max(1, line - 2);
  const last = Math.min(lines.length, line + 2);
  const width = String(last).length;
  const out: string[] = [];
  for (let n = first; n <= last; n++) {
    out.push(`${n === line ? ">" : " "} ${String(n).padStart(width)} | ${lines[n - 1]!.replace(/\r$/, "")}`);
    if (n === line) out.push(`  ${" ".repeat(width)} | ${" ".repeat(Math.max(0, column - 1))}^`);
  }
  return out.join("\n");
}

/** What the overlay says about a problem found before anything ran. */
export function problemReport(problem: Problem, source?: string): { title: OverlayTitle; message: string } {
  const message = `${problem.file}: ${problem.message}`;
  switch (problem.kind) {
    case "syntax": {
      const frame = source !== undefined && problem.line ? `\n\n${codeFrame(source, problem.line, problem.column)}` : "";
      return { title: "Syntax error", message: message + frame };
    }
    case "unsupported-import":
      return { title: "Missing package", message: `${message}\n${problem.hint}` };
    default:
      return { title: "Failed to start", message: `${message}\n${problem.hint}` };
  }
}

/** A package of React, made to look like a CommonJS module. */
export function reactModule(pkg: object): object {
  return { ...pkg, __esModule: true, default: pkg };
}

/**
 * Another library, made to look like a CommonJS module. Asking it for a name it
 * does not export, such as an icon that does not exist, says so instead of
 * giving undefined.
 */
export function strictModule(name: string, namespace: object): object {
  return new Proxy<Record<string | symbol, unknown>>(
    { ...namespace, __esModule: true },
    {
      get(target, key, receiver) {
        // "then" is asked of whatever a dynamic import resolves to.
        if (typeof key === "symbol" || key === "then" || key in target) return Reflect.get(target, key, receiver);
        if (key === "default") throw new Error(`"${name}" has no default export. Import by name: import { Name } from "${name}".`);
        throw new Error(`"${name}" has no export named "${key}".`);
      },
    },
  );
}

export function packageModule(name: string, exports: object): object {
  return isReactModule(name) ? reactModule(exports) : strictModule(name, exports);
}

type ModuleFunction = (require: (specifier: string) => unknown, module: { exports: unknown }, exports: unknown) => void;

// Turns compiled code into a function. This runs the code of the artifact in
// the page of the artifact, which can do nothing there that its script could
// not. A content security policy there would need 'unsafe-eval'.
function moduleFunction(node: ModuleNode): ModuleFunction {
  try {
    const body = `${node.code}\n//# sourceURL=${encodeURI(node.path)}`;
    return new Function("require", "module", "exports", body) as ModuleFunction;
  } catch (error) {
    // What the compiler lets through and the engine does not.
    throw new CompileError(`${node.path}: ${error instanceof Error ? error.message : String(error)}`);
  }
}

/** Runs the entry of a graph without problems and returns its exports. */
export function runModules(graph: Graph, packages: ReadonlyMap<string, unknown>): Record<string, unknown> {
  const loaded = new Map<string, { exports: unknown }>();
  const load = (path: string): unknown => {
    const existing = loaded.get(path);
    // In a cycle, what the module has exported so far.
    if (existing) return existing.exports;
    const node = graph.modules.get(path)!;
    const module = { exports: {} as unknown };
    loaded.set(path, module);
    const require = (specifier: string): unknown => {
      const dependency = node.deps.get(specifier);
      if (!dependency) {
        throw new Error(`Cannot load "${specifier}": only an import written as a literal string is loaded.`);
      }
      return dependency.type === "module" ? load(dependency.path) : packages.get(dependency.name);
    };
    moduleFunction(node).call(module.exports, require, module, module.exports);
    return module.exports;
  };
  return load(graph.entry) as Record<string, unknown>;
}

const elementTypes = [Symbol.for("react.transitional.element"), Symbol.for("react.element")];
const wrapperTypes = [Symbol.for("react.memo"), Symbol.for("react.forward_ref"), Symbol.for("react.lazy")];

const kindOf = (value: unknown) => (typeof value === "object" && value !== null ? (value as { $$typeof?: symbol }).$$typeof : undefined);

export type Shown = { type: "component" | "element"; value: unknown };

function shown(value: unknown): Shown | null {
  if (typeof value === "function") return { type: "component", value };
  const kind = kindOf(value);
  if (kind === undefined) return null;
  if (elementTypes.includes(kind)) return { type: "element", value };
  return wrapperTypes.includes(kind) ? { type: "component", value } : null;
}

/**
 * What to show: the default export, else App, else the first export that is a
 * function with a capital name (spec 10 section 9.2).
 */
export function pickComponent(exports: Record<string, unknown>): Shown | null {
  const named = shown(exports.default) ?? shown(exports.App);
  if (named) return named;
  const key = Object.keys(exports).find((name) => /^\p{Lu}/u.test(name) && typeof exports[name] === "function");
  return key === undefined ? null : shown(exports[key]);
}

export function noComponentMessage(exports: Record<string, unknown>): string {
  const names = Object.keys(exports).filter((name) => name !== "__esModule");
  return `Export a component as default, or as App.\nExports found: ${names.join(", ") || "none"}`;
}

/** An error as text. The stack of WebKit does not hold the message. */
export function describeError(error: unknown): string {
  if (!(error instanceof Error)) return String(error);
  const head = String(error);
  const stack = error.stack ?? "";
  if (!stack) return head;
  return stack.startsWith(head) ? stack : `${head}\n\n${stack}`;
}
