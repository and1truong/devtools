// The rules for the paths of an artifact (spec 10 sections 3.4 and 3.5), kept in
// step with those of the server (spec 09 line 35,
// ccviewer/internal/artifacts/pathrules.go), so that what the tool writes can be
// uploaded. Paths are relative and use "/".

// The list of the app's import, not a copy of it.
import sensitive from "../../ccviewer/internal/artifacts/sensitive.json";
import { Refusal } from "./errors";

export const maxPathBytes = 240;
export const maxPathSegments = 16;
export const maxSegmentBytes = 255;

const bytes = (text: string) => Buffer.byteLength(text, "utf8");

/** Why a path must not be a file of an artifact, or null. */
export function pathProblem(path: string): string | null {
  if (path === "") return "it is empty";
  if (path.startsWith("/")) return "it is absolute";
  if (path.endsWith("/")) return "it ends with a slash";
  if (path.includes("\\")) return "it has a backslash";
  if (/\p{Cc}/u.test(path)) return "it has a control character";
  if (/\p{Cs}/u.test(path)) return "it is not valid Unicode";
  if (/^[a-z]:/i.test(path)) return "it starts with a drive name";
  const segments = path.split("/");
  if (segments.some((s) => s === "" || s === "." || s === "..")) return 'it has an empty, "." or ".." segment';
  // What macOS adds by itself.
  if (segments.some((s) => s === "__MACOSX" || s === ".DS_Store")) return "it is a Macintosh junk file";
  if (bytes(path) > maxPathBytes) return `it is longer than ${maxPathBytes} bytes`;
  if (segments.length > maxPathSegments) return `it has more than ${maxPathSegments} segments`;
  // Cannot happen while a whole path is the shorter limit; the rule is its own.
  if (segments.some((s) => bytes(s) > maxSegmentBytes)) return `a segment is longer than ${maxSegmentBytes} bytes`;
  return null;
}

export function checkPath(path: string): void {
  const problem = pathProblem(path);
  if (problem !== null) throw new Refusal(`unsafe path "${path}": ${problem}`);
}

// Equal for two paths that can be one file: they differ only in case, or in how
// their accents are written (pathKey of the server).
function pathKey(path: string): string {
  return path.normalize("NFC").toLowerCase().normalize("NFC");
}

/** No two paths that can be one file, and no file where another has a folder. */
export function checkDuplicates(paths: readonly string[]): void {
  const files = new Set<string>();
  const folders = new Set<string>();
  for (const path of paths) {
    const key = pathKey(path);
    const duplicate = () => new Refusal(`duplicate path "${path}"`);
    if (files.has(key) || folders.has(key)) throw duplicate();
    files.add(key);
    for (let i = key.indexOf("/"); i >= 0; i = key.indexOf("/", i + 1)) {
      const folder = key.slice(0, i);
      if (files.has(folder)) throw duplicate();
      folders.add(folder);
    }
  }
}

/** The names the tool writes itself, whatever their case. */
export function checkReserved(path: string): void {
  const lower = path.toLowerCase();
  if (lower === "index.html") throw new Refusal(`"${path}" is reserved: the tool writes index.html itself`);
  if (lower.split("/", 1)[0] === "vendor") {
    throw new Refusal(`"${path}" is reserved: the tool writes the vendor folder itself`);
  }
}

// path.Match of Go, as far as the list uses it: "*" and plain characters.
const sensitivePatterns = sensitive.names.map(
  (pattern) => new RegExp(`^${pattern.split("*").map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("[^/]*")}$`),
);

// strings.ToLower of Go, which unlike JavaScript turns "\u0130" into a plain "i".
const lower = (name: string) => name.replaceAll("\u0130", "i").toLowerCase();

/** Whether a file of that name holds keys, credentials or other secrets, by the list. */
export function isSensitiveName(name: string): boolean {
  const asMatched = lower(name);
  return sensitivePatterns.some((pattern) => pattern.test(asMatched));
}

/** Whether a folder of that name is left out of an artifact, whole. */
export function isLeftOutFolder(name: string): boolean {
  return name.startsWith(".") || lower(name) === "node_modules" || name === "__MACOSX";
}

/** Whether the file at path is left out of an artifact: hidden or sensitive. */
export function isLeftOut(path: string): boolean {
  const segments = path.split("/");
  const name = segments.pop()!;
  return segments.some(isLeftOutFolder) || name.startsWith(".") || isSensitiveName(name);
}
