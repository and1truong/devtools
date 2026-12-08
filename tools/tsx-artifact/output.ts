// Writing the artifact (spec 10 sections 4.1 and 4.2). The tool replaces and
// removes only what it wrote itself: an output folder lists its files with their
// hashes in vendor/tsx-artifact.json, and a zip says so in its comment (zip.ts).
// Anything else found in either place is a refusal, but for the .DS_Store files
// Finder puts into a folder: those move along into the new output.

import { createHash } from "node:crypto";
import {
  lstatSync,
  mkdirSync,
  mkdtempSync,
  readdirSync,
  realpathSync,
  renameSync,
  rmdirSync,
  rmSync,
  statSync,
  unlinkSync,
  writeFileSync,
  type Stats,
} from "node:fs";
import { dirname, join } from "node:path";

import { errorCode, reason, Refusal } from "./errors";
import { decode, readRegular, type Input } from "./input";
import { checkDuplicates, pathProblem } from "./paths";
import { buildZip, isOwnZip, type Entry } from "./zip";

/** The list of what an output folder holds. It is not part of the zip. */
export const markerPath = "vendor/tsx-artifact.json";

const markerTool = "tsx-artifact";
const finderName = ".DS_Store";
const manifestName = "manifest.json";
const wrapperName = "wrapper.html";
// More than any list or zip of this tool takes.
const maxMarkerBytes = 4 << 20;
const maxOwnZipBytes = 256 << 20;

const sha256 = (data: Uint8Array) => createHash("sha256").update(data).digest("hex");
const byName = (a: string, b: string) => (a < b ? -1 : a > b ? 1 : 0);

// The folders a path is in, the outermost first.
function foldersOf(path: string): string[] {
  const parts = path.split("/");
  return parts.slice(1).map((_, i) => parts.slice(0, i + 1).join("/"));
}

/**
 * The files of the vendor bundle built by `make vendor`, with its manifest,
 * each as the manifest describes it.
 */
export function readVendor(folder: string): Map<string, Uint8Array> {
  const damaged = () => new Refusal(`the vendor bundle in "${folder}" is damaged: run "make vendor" again`);
  let manifest: Uint8Array;
  try {
    manifest = readRegular(join(folder, manifestName), maxMarkerBytes);
  } catch {
    throw new Refusal(`no vendor bundle in "${folder}": run "make vendor" first`);
  }
  const files = new Map<string, Uint8Array>([[manifestName, manifest]]);
  try {
    const listed = (JSON.parse(decode(manifest)) as { files: { file: string; size: number; sha256: string }[] }).files;
    for (const item of listed) {
      if (item.file.includes("/") || pathProblem(item.file) !== null) throw damaged();
      const data = readRegular(join(folder, item.file), 32 << 20);
      if (data.length !== item.size || sha256(data) !== item.sha256) throw damaged();
      files.set(item.file, data);
    }
  } catch {
    throw damaged();
  }
  if (!files.has(wrapperName)) throw damaged();
  return files;
}

const escapes: Record<string, string> = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&#34;", "'": "&#39;" };
const escapeHTML = (text: string) => text.replace(/[&<>"']/g, (c) => escapes[c]!);

/**
 * The page of the artifact from wrapper.html. In one pass: nothing put in is
 * read again, so a title may spell a placeholder.
 */
export function wrapperPage(template: string, title: string, entry: string, tailwind: boolean): string {
  const values: Record<string, string> = {
    TITLE: title,
    ENTRY: `./${entry.split("/").map(encodeURIComponent).join("/")}`,
    TAILWIND: tailwind ? "on" : "off",
  };
  return template.replace(/__ART_(TITLE|ENTRY|TAILWIND)__/g, (_, name: string) => escapeHTML(values[name]!));
}

/** The files of the artifact: index.html first, the rest sorted by name. */
export function artifactFiles(input: Input, vendor: Map<string, Uint8Array>, title: string, tailwind: boolean): Entry[] {
  const page = wrapperPage(decode(vendor.get(wrapperName)!), title, input.entry, tailwind);
  const rest: Entry[] = [
    ...[...input.files].map(([name, data]) => ({ name, data })),
    ...[...vendor].map(([name, data]) => ({ name: `vendor/${name}`, data })),
  ].sort((a, b) => byName(a.name, b.name));
  const files = [{ name: "index.html", data: new TextEncoder().encode(page) }, ...rest];
  checkDuplicates([markerPath, ...files.map((f) => f.name)]);
  return files;
}

function lstat(path: string): Stats | undefined {
  try {
    return lstatSync(path);
  } catch (error) {
    if (errorCode(error) === "ENOENT") return undefined;
    throw new Refusal(`cannot use "${path}": ${reason(error)}`);
  }
}

// Whether path, or a folder it is in, is the file or folder of that status.
// By identity, not by name: case and links do not count.
function isWithin(path: string, of: Stats): boolean {
  for (let at = path; ; at = dirname(at)) {
    const stat = statSync(at);
    if (stat.dev === of.dev && stat.ino === of.ino) return true;
    if (at === dirname(at)) return false;
  }
}

// As much of path as exists, with its links followed.
function existingPart(path: string): string {
  for (let at = path; ; at = dirname(at)) {
    try {
      return realpathSync(at);
    } catch (error) {
      if (errorCode(error) !== "ENOENT" || at === dirname(at)) throw new Refusal(`cannot use "${path}": ${reason(error)}`);
    }
  }
}

interface Previous {
  /** What is there of the list, without the list itself. */
  files: string[];
  folders: string[];
  /** The files of Finder in the folder and in those of the list. */
  finder: string[];
}

const notReplacing = (folder: string, why: string) =>
  new Refusal(`not replacing "${folder}": ${why}. Choose another --out, or remove the folder yourself.`);

// What a previous run wrote into folder, if folder still holds that, unchanged,
// and nothing else but files of Finder. A file of the list that is gone does not
// matter.
function previousOutput(folder: string, shown = folder): Previous {
  const refuse = (why: string) => notReplacing(shown, why);
  const foreign = () => refuse("it is not empty and is not an output of this tool");
  let listed: Map<string, unknown>;
  try {
    if (!lstatSync(join(folder, "vendor")).isDirectory()) throw foreign();
    const marker = JSON.parse(decode(readRegular(join(folder, markerPath), maxMarkerBytes))) as {
      tool?: unknown;
      files?: unknown;
    };
    if (marker.tool !== markerTool || typeof marker.files !== "object" || marker.files === null) throw foreign();
    listed = new Map(Object.entries(marker.files));
  } catch {
    throw foreign();
  }
  if ([...listed.keys()].some((path) => pathProblem(path) !== null)) throw foreign();
  const folders = new Set(["vendor", ...[...listed.keys()].flatMap(foldersOf)]);
  const found: Previous = { files: [], folders: [], finder: [] };
  const visit = (inside: string) => {
    for (const name of readdirSync(join(folder, inside))) {
      const path = inside ? `${inside}/${name}` : name;
      const stat = lstatSync(join(folder, path));
      if (stat.isDirectory() && folders.has(path)) {
        visit(path);
        // After what is in it: the order in which they can be removed.
        found.folders.push(path);
        continue;
      }
      if (stat.isFile() && path === markerPath) continue;
      // By that very name, and a regular file only: a link or a folder is not one.
      if (stat.isFile() && name === finderName) {
        found.finder.push(path);
        continue;
      }
      if (!stat.isFile() || !listed.has(path)) throw refuse(`this tool did not write "${path}" in it`);
      if (sha256(readRegular(join(folder, path), stat.size)) !== listed.get(path)) {
        throw refuse(`"${path}" in it was changed`);
      }
      found.files.push(path);
    }
  };
  visit("");
  return found;
}

function isFolder(path: string): boolean {
  try {
    return lstatSync(path).isDirectory();
  } catch {
    return false;
  }
}

// Copies the files of Finder from the previous output into the new one, which is
// not in place yet: the previous ones are removed only after it is. One whose
// folder the new output does not have would be lost, so nothing is replaced.
function carryOver(previous: string, fresh: string, finder: readonly string[], shown: string): void {
  for (const path of finder) {
    if (!isFolder(join(fresh, dirname(path)))) {
      throw notReplacing(shown, `the new output has no folder for "${path}" (delete that file to go on)`);
    }
    const from = join(previous, path);
    writeFileSync(join(fresh, path), readRegular(from, lstatSync(from).size), { flag: "wx" });
  }
}

// Removes a previous output, file by file and then folder by folder. Nothing
// recursive, so nothing else can go with it.
function removePrevious(folder: string, { files, folders, finder }: Previous): void {
  for (const path of [...files, markerPath, ...finder]) unlinkSync(join(folder, path));
  for (const path of folders) rmdirSync(join(folder, path));
  rmdirSync(folder);
}

type Existing = "absent" | "empty" | "previous";

// What is at the output folder, if the artifact may be written there.
function outputState(out: string): Existing {
  const stat = lstat(out);
  if (!stat) return "absent";
  if (stat.isSymbolicLink()) throw new Refusal(`the output "${out}" is a symlink`);
  if (!stat.isDirectory()) throw new Refusal(`the output "${out}" is not a folder`);
  if (readdirSync(out).length === 0) return "empty";
  previousOutput(out);
  return "previous";
}

function checkZipTarget(input: Input, path: string): void {
  const stat = lstat(path);
  if (!stat) return;
  if (!stat.isFile()) throw new Refusal(`the zip target "${path}" is not a regular file`);
  const isSource = [...input.files.keys()].some((source) => {
    const other = statSync(join(input.root, source));
    return other.dev === stat.dev && other.ino === stat.ino;
  });
  if (isSource) throw new Refusal(`writing the zip "${path}" would overwrite a source file`);
  if (stat.size > maxOwnZipBytes || !isOwnZip(readRegular(path, maxOwnZipBytes))) {
    throw new Refusal(`not replacing "${path}": it is not a zip of this tool. Move it, or choose another --out.`);
  }
}

/** Refuses an output folder, or zip, that must not be written (section 4.1). */
export function checkOutput(input: Input, out: string, zip: boolean): void {
  const stat = lstat(out);
  if (stat?.isSymbolicLink()) throw new Refusal(`the output "${out}" is a symlink`);

  // Inside the source: in the folder that is packaged.
  if (input.mode === "folder" && isWithin(existingPart(out), statSync(input.root))) {
    throw new Refusal(`the output "${out}" is inside the source folder`);
  }
  // Containing the source: nothing that was read may be in what is replaced.
  if (stat) {
    const read = [...input.files.keys()].map((path) => join(input.root, path));
    if (input.mode === "folder") read.push(input.root);
    if (read.some((path) => isWithin(realpathSync(path), stat))) {
      throw new Refusal(`the output "${out}" contains the source`);
    }
  }
  outputState(out);
  if (zip) checkZipTarget(input, `${out}.zip`);
}

export interface Written {
  zip?: { path: string; size: number };
  /** What could not be tidied away. */
  warnings: string[];
}

export interface WriteOptions {
  input: Input;
  files: readonly Entry[];
  out: string;
  zip: boolean;
  /** Called when all is staged and nothing is replaced yet: for the tests. */
  beforeReplace?: () => void;
}

/**
 * Writes the folder, and the zip, next to where they go, then moves them there:
 * each is complete, or what was there is still there.
 */
export function writeOutput({ input, files, out, zip, beforeReplace }: WriteOptions): Written {
  checkOutput(input, out, zip);
  const archive = zip ? buildZip(files) : undefined;

  const parent = dirname(out);
  mkdirSync(parent, { recursive: true });
  // On the file system of the output, so that a rename moves a whole folder.
  const staging = mkdtempSync(join(parent, `.${markerTool}-staging-`));
  const fresh = join(staging, "new");
  const freshZip = join(staging, "new.zip");
  const old = join(staging, "old");
  const written: Written = { warnings: [] };
  try {
    mkdirSync(fresh);
    const hashes: Record<string, string> = {};
    for (const { name, data } of files) {
      mkdirSync(dirname(join(fresh, name)), { recursive: true });
      writeFileSync(join(fresh, name), data, { flag: "wx" });
      hashes[name] = sha256(data);
    }
    mkdirSync(dirname(join(fresh, markerPath)), { recursive: true });
    const marker = JSON.stringify({ tool: markerTool, files: hashes }, null, 2);
    writeFileSync(join(fresh, markerPath), `${marker}\n`, { flag: "wx" });
    if (archive) writeFileSync(freshZip, archive, { flag: "wx" });

    beforeReplace?.();
    // Again, last: what is there may have changed while this was written.
    if (zip) checkZipTarget(input, `${out}.zip`);
    if (outputState(out) === "previous") {
      renameSync(out, old);
      let previous: Previous;
      try {
        // Once more, where nobody adds to it any more.
        previous = previousOutput(old, out);
        carryOver(old, fresh, previous.finder, out);
        renameSync(fresh, out);
      } catch (error) {
        try {
          renameSync(old, out);
        } catch (restore) {
          throw new Refusal(`the previous output is left in "${old}": ${reason(restore)}`);
        }
        throw error;
      }
      try {
        removePrevious(old, previous);
      } catch (error) {
        written.warnings.push(`the previous output is left in "${old}": ${reason(error)}`);
      }
    } else {
      // Over nothing or an empty folder; with anything else there, this fails.
      renameSync(fresh, out);
    }
    if (archive) {
      renameSync(freshZip, `${out}.zip`);
      written.zip = { path: `${out}.zip`, size: archive.length };
    }
  } finally {
    // Only what was made here: "old" stays while anything of it is left.
    rmSync(fresh, { recursive: true, force: true });
    rmSync(freshZip, { force: true });
    try {
      rmdirSync(staging);
    } catch (error) {
      written.warnings.push(`"${staging}" is left behind: ${reason(error)}`);
    }
  }
  return written;
}
