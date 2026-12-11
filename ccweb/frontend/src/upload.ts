// Uploads: what stands in for MyGo's file dialog and file drops. The user's one
// file, folder or zip is sent to POST /upload (docs/ccweb/01-architecture.md
// section 8, WR11) and the server answers with the path it stored it at, which
// is what Artifacts.Inspect and Create take. A drop of several items uploads
// nothing; the listeners get placeholders and the server says so.

import type { FileDrop } from "mygo-runtime";
// The list of the app's import, not a copy of it (bundled, as the TSX tool does).
import sensitive from "../../../core/artifacts/sensitive.json";
import { CallError, failureText, type FetchFn } from "./rpc.ts";

/** The import's own limits (core/artifacts/import.go), with its texts. */
export const MAX_FILES = 2000;
export const MAX_BYTES = 200 * 1024 * 1024;
export const TOO_MANY_FILES = "too many files (limit 2000)";
export const TOO_LARGE = "upload too large (limit 200 MB)";
export const NOTHING_CHOSEN = "Choose a file, folder or zip to continue";
export const FOLDER_UNREADABLE = "The folder could not be read";
export const FOLDER_EMPTY = "The folder is empty";

/** The kinds of file the picker offers, as Artifacts.PickFiles("file") asks. */
export const FILE_ACCEPT = ".html,.htm,.md,.tsx,.jsx,.zip";

export type PickMode = "file" | "folder";

// What the user chose, ready to send: the manifest, and one blob for each of its
// files in the same order.
export interface Manifest {
  root: string;
  kind: "file" | "folder";
  files: { path: string; size: number }[];
  dirs: string[];
}

export interface Prepared {
  manifest: Manifest;
  blobs: Blob[];
}

// path.Match of Go, as far as the list uses it: "*" and plain characters.
const sensitivePatterns = sensitive.names.map(
  (pattern) => new RegExp(`^${pattern.split("*").map((part) => part.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")).join("[^/]*")}$`),
);

// strings.ToLower of Go, which unlike JavaScript turns "\u0130" into a plain "i".
const lower = (name: string) => name.replaceAll("\u0130", "i").toLowerCase();

/**
 * What the import leaves out of p by its names alone: a hidden name (except
 * .well-known) anywhere in the path, node_modules as a directory, or a file whose
 * name is in core/artifacts/sensitive.json (keys, credentials, state files). It is
 * the path up to the first such name, ending in "/" when that is a directory, and
 * "" when nothing is skipped. The same as skippedPart in core/artifacts;
 * core/testdata/skip-cases.json holds both to it. A file that is left out is not
 * read: nothing of it leaves the browser.
 */
export function skippedPart(path: string, isDir: boolean): string {
  const segments = path.split("/");
  for (let i = 0; i < segments.length; i++) {
    const dir = isDir || i < segments.length - 1;
    const name = lower(segments[i]!);
    const skip =
      (name.startsWith(".") && name !== ".well-known") ||
      (dir && name === "node_modules") ||
      (!dir && sensitivePatterns.some((pattern) => pattern.test(name)));
    if (!skip) continue;
    return segments.slice(0, i + 1).join("/") + (dir ? "/" : "");
  }
  return "";
}

// Collects what is to be sent, and refuses what the import would, early.
class Collector {
  readonly files: Manifest["files"] = [];
  readonly blobs: Blob[] = [];
  private readonly dirSet = new Set<string>();
  private total = 0;

  constructor(private readonly method: string) {}

  fail(message: string): never {
    throw new CallError(this.method, message);
  }

  /** A directory left out whole: listed so that the import names it, never walked. */
  skipDir(path: string): void {
    this.dirSet.add(path.replace(/\/$/, ""));
  }

  /** A file; blob is not read when the file is skipped. */
  add(path: string, blob: Blob | null): void {
    if (this.files.length >= MAX_FILES) this.fail(TOO_MANY_FILES);
    const size = blob?.size ?? 0;
    if ((this.total += size) > MAX_BYTES) this.fail(TOO_LARGE);
    this.files.push({ path, size });
    this.blobs.push(blob ?? new Blob([]));
  }

  get dirs(): string[] {
    return [...this.dirSet];
  }
}

/** The file of a picker in "file" mode, or the folder of one in "folder" mode. */
export function prepareInput(files: ArrayLike<File>, mode: PickMode, method = "Artifacts.PickFiles"): Prepared {
  const list = Array.from(files);
  if (list.length === 0) throw new CallError(method, NOTHING_CHOSEN);
  const c = new Collector(method);
  if (mode === "file") {
    const file = list[0]!;
    // A hidden or sensitive file is not read: the import refuses it by its name.
    c.add(file.name, skippedPart(file.name, false) ? null : file);
    return { manifest: { root: file.name, kind: "file", files: c.files, dirs: [] }, blobs: c.blobs };
  }
  let root = "";
  for (const file of list) {
    const [top, ...rest] = (file.webkitRelativePath || file.name).split("/");
    if (!rest.length || !top || (root && top !== root)) throw new CallError(method, FOLDER_UNREADABLE);
    root = top;
    const path = rest.join("/");
    const part = skippedPart(path, false);
    if (part.endsWith("/")) c.skipDir(part);
    else c.add(path, part ? null : file);
  }
  return { manifest: { root, kind: "folder", files: c.files, dirs: c.dirs }, blobs: c.blobs };
}

/** The parts of a dropped entry (FileSystemEntry) that are used; tests make their own. */
export interface EntryLike {
  readonly isFile: boolean;
  readonly isDirectory: boolean;
  readonly name: string;
  file?(ok: (file: File) => void, fail: (error: unknown) => void): void;
  createReader?(): {
    readEntries(ok: (entries: EntryLike[]) => void, fail: (error: unknown) => void): void;
  };
}

const fileOf = (entry: EntryLike): Promise<File> =>
  new Promise((ok, fail) => (entry.file ? entry.file(ok, fail) : fail(new Error("not a file"))));

// readEntries gives a batch at a time, until an empty one.
async function childrenOf(entry: EntryLike): Promise<EntryLike[]> {
  const reader = entry.createReader?.();
  if (!reader) throw new Error("not a directory");
  const all: EntryLike[] = [];
  for (;;) {
    const batch = await new Promise<EntryLike[]>((ok, fail) => reader.readEntries(ok, fail));
    if (batch.length === 0) return all;
    all.push(...batch);
  }
}

/** The file or folder of a drop. A skipped directory is not walked. */
export async function prepareEntry(entry: EntryLike, method = "Artifacts.PickFiles"): Promise<Prepared> {
  const c = new Collector(method);
  try {
    if (entry.isFile) {
      c.add(entry.name, skippedPart(entry.name, false) ? null : await fileOf(entry));
      return { manifest: { root: entry.name, kind: "file", files: c.files, dirs: [] }, blobs: c.blobs };
    }
    const walk = async (dir: EntryLike, prefix: string): Promise<void> => {
      for (const child of await childrenOf(dir)) {
        const path = prefix + child.name;
        const part = skippedPart(path, child.isDirectory);
        if (child.isDirectory) {
          if (part) c.skipDir(part);
          else await walk(child, path + "/");
        } else {
          c.add(path, part ? null : await fileOf(child));
        }
      }
    };
    await walk(entry, "");
  } catch (error) {
    if (error instanceof CallError) throw error;
    throw new CallError(method, entry.isFile ? `${entry.name} could not be read` : FOLDER_UNREADABLE);
  }
  return { manifest: { root: entry.name, kind: "folder", files: c.files, dirs: c.dirs }, blobs: c.blobs };
}

/**
 * POST /upload: the manifest, then each file as a part named f, in the order of
 * the manifest. Returns the path the server stored it at. The file name of a
 * part is not used (Go keeps only a base name), the manifest says where it goes.
 */
export async function sendUpload(
  prepared: Prepared,
  method = "Artifacts.PickFiles",
  doFetch: FetchFn = (input, init) => fetch(input, init),
): Promise<string> {
  const form = new FormData();
  form.append("manifest", JSON.stringify(prepared.manifest));
  for (const blob of prepared.blobs) form.append("f", blob, "f");
  let res: Response;
  try {
    // No Content-Type: the browser adds the boundary.
    res = await doFetch("/upload", { method: "POST", body: form, credentials: "same-origin", cache: "no-store" });
  } catch (error) {
    throw new CallError(method, `Could not reach ccweb: ${error instanceof Error ? error.message : String(error)}`);
  }
  if (!res.ok) throw new CallError(method, await failureText(res));
  try {
    const body: unknown = JSON.parse(await res.text());
    if (typeof body === "object" && body !== null && "path" in body && typeof body.path === "string" && body.path !== "") return body.path;
  } catch {
    // below
  }
  throw new CallError(method, "The reply of ccweb is not what was expected");
}

/** The part of an <input type=file> that the picker uses; tests make their own. */
export interface InputLike {
  type: string;
  accept: string;
  webkitdirectory: boolean;
  hidden: boolean | string;
  files: ArrayLike<File> | null;
  addEventListener(type: "change" | "cancel", listener: () => void): void;
  click(): void;
  remove(): void;
}

export interface PickerEnv {
  createInput(): InputLike;
  /** Puts the input in the page, as some browsers open no dialog for one that is not. */
  attach(input: InputLike): void;
  upload(prepared: Prepared): Promise<string>;
}

/**
 * Artifacts.PickFiles: opens the browser's dialog for a file or a folder (the
 * click is made before this returns: a browser opens nothing for a click that
 * comes after an await), then uploads the choice. Resolves [] when the user
 * cancels, rejects with FOLDER_EMPTY for a folder with no file, else the path
 * of the upload.
 */
export function pickFiles(mode: PickMode, env: PickerEnv): Promise<string[]> {
  const input = env.createInput();
  input.type = "file";
  input.hidden = true;
  if (mode === "folder") input.webkitdirectory = true;
  else input.accept = FILE_ACCEPT;
  return new Promise<string[]>((resolve, reject) => {
    input.addEventListener("change", () => {
      const files = Array.from(input.files ?? []);
      input.remove();
      // The input is new, so a change with no file is a folder with nothing in
      // it (a cancel is the other event): say so, the screen shows the text.
      if (files.length === 0) return mode === "folder" ? reject(new CallError("Artifacts.PickFiles", FOLDER_EMPTY)) : resolve([]);
      try {
        void env.upload(prepareInput(files, mode)).then((path) => resolve([path]), reject);
      } catch (error) {
        reject(error);
      }
    });
    input.addEventListener("cancel", () => {
      input.remove();
      resolve([]);
    });
    env.attach(input);
    input.click();
  });
}

/** What a browser's drop event has that the drop needs; tests make their own. */
export interface DropLike {
  readonly clientX: number;
  readonly clientY: number;
  readonly dataTransfer: {
    readonly types: ArrayLike<string>;
    readonly items?: ArrayLike<{ readonly kind: string; webkitGetAsEntry?(): EntryLike | null }>;
    readonly files?: ArrayLike<File>;
  } | null;
}

export interface DropEnv {
  upload(prepared: Prepared): Promise<string>;
}

export interface Drops {
  subscribe(listener: (drop: FileDrop) => void): () => void;
  /** Listens for drops of files on the target. */
  install(target: EventTarget): void;
  /** Handles one drop; install calls it. */
  handle(event: DropLike): Promise<void>;
  /**
   * What an Artifacts.Inspect or Create call that names the placeholder of a
   * failed drop answers with: the reason, not "bad path". null for any other call.
   */
  failure(method: string, args: unknown[]): string | null;
}

const FAILED = "failed:";
const SEVERAL = "several:";
const KEPT_FAILURES = 20;

/**
 * Drops of files on the page. One item is uploaded and its path given to the
 * listeners. Several are not uploaded: the listeners get one placeholder each
 * (the server answers a call with more than one path with its several-items
 * text before it looks at them). An upload that fails gives one placeholder, and
 * the next Inspect or Create that names it fails with the reason.
 */
export function createDrops(env: DropEnv): Drops {
  const listeners = new Set<(drop: FileDrop) => void>();
  const failures = new Map<string, string>();
  let counter = 0;

  const deliver = (paths: string[], event: DropLike) => {
    for (const listener of [...listeners]) listener({ paths, x: event.clientX, y: event.clientY });
  };

  async function handle(event: DropLike): Promise<void> {
    const transfer = event.dataTransfer;
    if (!transfer || !Array.from(transfer.types).includes("Files")) return;
    // Nobody to give the result to (no screen takes drops): upload nothing.
    if (listeners.size === 0) return;
    // The entries are only available while the event is handled.
    const items = Array.from(transfer.items ?? []).filter((item) => item.kind === "file");
    const entries = items.map((item) => item.webkitGetAsEntry?.() ?? null);
    const files = Array.from(transfer.files ?? []);
    const count = items.length || files.length;
    if (count === 0) return;
    if (count > 1) {
      deliver(Array.from({ length: count }, (_, i) => `${SEVERAL}${i + 1}`), event);
      return;
    }
    try {
      const entry = entries[0];
      const prepared = entry ? await prepareEntry(entry) : prepareInput(files, "file");
      deliver([await env.upload(prepared)], event);
    } catch (error) {
      const id = `${FAILED}${++counter}`;
      failures.set(id, error instanceof Error ? error.message : String(error));
      for (const old of [...failures.keys()].slice(0, Math.max(0, failures.size - KEPT_FAILURES))) failures.delete(old);
      deliver([id], event);
    }
  }

  return {
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    install(target) {
      target.addEventListener("drop", (event) => void handle(event as unknown as DropLike));
    },
    handle,
    failure(method, args) {
      let paths: unknown;
      if (method === "Artifacts.Inspect") paths = args[0];
      else if (method === "Artifacts.Create") paths = (args[0] as { paths?: unknown } | null | undefined)?.paths;
      else return null;
      if (!Array.isArray(paths)) return null;
      for (const path of paths) if (typeof path === "string" && failures.has(path)) return failures.get(path)!;
      return null;
    },
  };
}

/** The picker of this page. */
export function browserPickerEnv(): PickerEnv {
  return {
    createInput: () => document.createElement("input"),
    attach: (input) => document.body.append(input as unknown as HTMLInputElement),
    upload: (prepared) => sendUpload(prepared),
  };
}
