// What is packaged (spec 10 section 3). The sources are data: they are read as
// bytes, without following a link, and never imported or run
// (docs/plan/04-security.md section 5).

import { closeSync, constants, fstatSync, lstatSync, openSync, readdirSync, readSync, type Stats } from "node:fs";
import { basename, dirname, join, resolve } from "node:path";

import { walk, type Graph } from "./analyze";
import { errorCode, reason, Refusal } from "./errors";
import { checkDuplicates, checkPath, checkReserved, isLeftOut, isLeftOutFolder, isSensitiveName } from "./paths";

export interface Limits {
  /** Bytes of one source file. */
  fileBytes: number;
  /** Bytes of all of them. */
  totalBytes: number;
  /** An artifact holds 2000 files: this leaves room for the vendor files. */
  files: number;
}

export const limits: Limits = { fileBytes: 5 * 1024 * 1024, totalBytes: 50 * 1024 * 1024, files: 2000 - 16 };

export interface Input {
  mode: "file" | "folder";
  /** The folder the paths below are relative to. */
  root: string;
  /** The name of the file or folder given. */
  name: string;
  entry: string;
  /** What is copied, by path. */
  files: Map<string, Uint8Array>;
  /** What the analysis found, from the entry on. */
  graph: Graph;
  /** The hidden and sensitive files not copied; a folder left out whole ends in "/". */
  skipped: string[];
}

// As the page reads a file with fetch: UTF-8, without a byte order mark.
export const decode = (data: Uint8Array) => new TextDecoder().decode(data);

/**
 * The bytes of a regular file of at most max bytes. Neither a link nor a pipe,
 * also one put there since it was looked at: no following, no waiting.
 */
export function readRegular(path: string, max: number): Uint8Array {
  let fd: number;
  try {
    fd = openSync(path, constants.O_RDONLY | constants.O_NOFOLLOW | constants.O_NONBLOCK);
  } catch (error) {
    if (errorCode(error) === "ELOOP") throw new Refusal(`"${path}" is a symlink`);
    throw new Refusal(`cannot read "${path}": ${reason(error)}`);
  }
  try {
    const stat = fstatSync(fd);
    if (!stat.isFile()) throw new Refusal(`"${path}" is not a regular file`);
    if (stat.size > max) throw new Refusal(`"${path}" is larger than ${max} bytes`);
    // One byte more, to see a file that grows while it is read.
    const buffer = Buffer.alloc(stat.size + 1);
    let length = 0;
    while (length < buffer.length) {
      const read = readSync(fd, buffer, length, buffer.length - length, null);
      if (read === 0) break;
      length += read;
    }
    if (length > stat.size) throw new Refusal(`"${path}" changed while it was read`);
    return buffer.subarray(0, length);
  } finally {
    closeSync(fd);
  }
}

// Keeps what is to be copied, within the limits.
function collector(limit: Limits) {
  const files = new Map<string, Uint8Array>();
  let total = 0;
  const add = (path: string, full: string) => {
    checkPath(path);
    checkReserved(path);
    if (files.size >= limit.files) throw new Refusal(`more than ${limit.files} source files`);
    const data = readRegular(full, limit.fileBytes);
    total += data.length;
    if (total > limit.totalBytes) throw new Refusal(`the sources are larger than ${limit.totalBytes} bytes`);
    files.set(path, data);
    return data;
  };
  return { files, add };
}

function lstat(path: string): Stats | undefined {
  try {
    return lstatSync(path);
  } catch (error) {
    // Also what cannot be the name of a file, as an import may spell one.
    if (["ENOENT", "ENOTDIR", "ENAMETOOLONG", "ERR_INVALID_ARG_VALUE"].includes(errorCode(error))) return undefined;
    throw new Refusal(`cannot read "${path}": ${reason(error)}`);
  }
}

// The status of root/path, or undefined for none. A link or a special file on
// the way is refused: a linked folder would lead out of root.
function inside(root: string, path: string): Stats | undefined {
  let full = root;
  let stat: Stats | undefined;
  for (const segment of path.split("/")) {
    if (stat && !stat.isDirectory()) return undefined;
    full = join(full, segment);
    stat = lstat(full);
    if (!stat) return undefined;
    if (stat.isSymbolicLink()) throw new Refusal(`"${full}" is a symlink`);
    if (!stat.isDirectory() && !stat.isFile()) throw new Refusal(`"${full}" is not a regular file`);
  }
  return stat;
}

// An import must not lead to a file that is not copied: the artifact would be
// broken, or would take another file in its place. Only whether it is there is
// looked at.
function refuseLeftOut(root: string, path: string): void {
  if (!isLeftOut(path)) return;
  const stat = lstat(join(root, path));
  if (stat && !stat.isDirectory()) {
    throw new Refusal(
      `an import leads to "${path}", a hidden or sensitive file, which is never packaged: rename it, or remove the import`,
    );
  }
}

// Single-file mode (section 3.1): the file and what it imports with a relative
// path, which is exactly what walk() reads. walk() never asks for a file outside
// the folder of the entry.
async function readFile(path: string, limit: Limits): Promise<Input> {
  const root = dirname(path);
  const entry = basename(path);
  if (!/\.(tsx|jsx|ts)$/.test(entry)) throw new Refusal(`"${path}" is not a .tsx, .jsx or .ts file`);
  // As the app refuses such a file chosen on its own.
  if (isLeftOut(entry)) throw new Refusal(`"${path}" looks like a hidden or sensitive file, which is never packaged`);
  const { files, add } = collector(limit);
  const graph = await walk(entry, (wanted) => {
    refuseLeftOut(root, wanted);
    if (!inside(root, wanted)?.isFile()) return undefined;
    return decode(add(wanted, join(root, wanted)));
  });
  if (!files.has(entry)) throw new Refusal(`cannot read "${path}"`);
  // Nothing is looked at but what is imported, so nothing else is left out.
  return { mode: "file", root, name: entry, entry, files, graph, skipped: [] };
}

// Folder mode (section 3.2): the whole folder but what starts with ".",
// node_modules and __MACOSX; and, as the app's import, the sensitive files (G17).
async function readFolder(root: string, limit: Limits): Promise<Input> {
  const { files, add } = collector(limit);
  const skipped: string[] = [];
  const visit = (folder: string) => {
    let names: string[];
    try {
      names = readdirSync(join(root, folder)).sort();
    } catch (error) {
      throw new Refusal(`cannot read "${join(root, folder)}": ${reason(error)}`);
    }
    for (const name of names) {
      // What macOS adds by itself, which the app too drops without a word.
      if (name === ".DS_Store") continue;
      const path = folder ? `${folder}/${name}` : name;
      const full = join(root, path);
      const stat = lstat(full);
      // A hidden name is left out whatever it is: a link is not followed.
      if (name.startsWith(".")) {
        skipped.push(stat?.isDirectory() ? `${path}/` : path);
        continue;
      }
      if (!stat) throw new Refusal(`"${full}" went away while it was read`);
      if (isLeftOutFolder(name) && (stat.isDirectory() || stat.isSymbolicLink())) {
        if (name !== "__MACOSX") skipped.push(stat.isDirectory() ? `${path}/` : path);
        continue;
      }
      if (stat.isSymbolicLink()) throw new Refusal(`"${full}" is a symlink`);
      if (stat.isDirectory()) {
        // Also the bound of the walk: 16 levels.
        checkPath(path);
        checkReserved(path);
        visit(path);
      } else if (stat.isFile()) {
        // By its name alone: it is not opened, and counts towards no limit.
        if (isSensitiveName(name)) skipped.push(path);
        else add(path, full);
      } else {
        throw new Refusal(`"${full}" is not a regular file`);
      }
    }
  };
  visit("");
  const entry = "index.tsx";
  if (!files.has(entry)) throw new Refusal(`"${root}" has no index.tsx`);
  const graph = await walk(entry, (wanted) => {
    refuseLeftOut(root, wanted);
    const data = files.get(wanted);
    return data && decode(data);
  });
  return { mode: "folder", root, name: basename(root), entry, files, graph, skipped: skipped.sort() };
}

/** Reads the file or folder at path, which is relative to cwd. */
export async function readInput(cwd: string, path: string, limit: Limits = limits): Promise<Input> {
  // resolve also drops a trailing "/", with which a link would be followed.
  const full = resolve(cwd, path);
  const stat = lstat(full);
  if (!stat) throw new Refusal(`"${full}" does not exist`);
  if (stat.isSymbolicLink()) throw new Refusal(`"${full}" is a symlink`);
  if (!stat.isDirectory() && !stat.isFile()) throw new Refusal(`"${full}" is not a regular file or a folder`);
  const input = stat.isDirectory() ? await readFolder(full, limit) : await readFile(full, limit);
  checkDuplicates([...input.files.keys()]);
  return input;
}
