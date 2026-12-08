// What the create form of an artifact says and decides (spec 09 lines 71 to 83).

import { isRelative, VENDOR_MODULES, walk } from "../../../../tools/tsx-artifact/analyze.ts";
import type { ArtifactInspection } from "../mygo.ts";
import { fileSize } from "./artifactEdit.ts";

// ---- The title ----

export interface TitleField {
  text: string;
  /** The user typed in it, so nothing fills it in any more. */
  edited: boolean;
}

export const emptyTitle: TitleField = { text: "", edited: false };

/** The title after what is chosen changed; "" for nothing chosen. */
export function autofill(title: TitleField, found: string): TitleField {
  return title.edited ? title : { text: found, edited: false };
}

/** The footer's hint, "" when the artifact can be created. */
export function footerHint(chosen: boolean, title: string): string {
  if (!chosen) return "Choose a file, folder or zip to continue";
  return title.trim() ? "" : "Add a title to continue";
}

// ---- The chosen file, folder or zip ----

const DETECTED: Record<string, string> = {
  html: "HTML document",
  md: "Markdown document",
  tsx: "React component (TSX)",
};

export const detected = (kind: string): string => DETECTED[kind] ?? kind;

const plural = (n: number, one: string): string => `${n} ${one}${n === 1 ? "" : "s"}`;

/** "N files · size", after "Zip archive · " or "Folder · " for those. */
export function summaryLine({ source, fileCount, size }: ArtifactInspection): string {
  const what = source === "zip" ? "Zip archive · " : source === "folder" ? "Folder · " : "";
  return `${what}${plural(fileCount, "file")} · ${fileSize(size)}`;
}

/** "plus N other files", "" when the entry is the only one. */
export function otherFiles(fileCount: number): string {
  return fileCount > 1 ? `plus ${plural(fileCount - 1, "other file")}` : "";
}

export interface TreeRow {
  /** The path, ending in "/" for a folder. */
  path: string;
  name: string;
  depth: number;
  folder: boolean;
  entry: boolean;
}

/** The rows of the tree of paths in order, each folder once above what it holds. */
export function treeRows(files: readonly string[], entry: string): TreeRow[] {
  const rows: TreeRow[] = [];
  const folders = new Set<string>();
  for (const file of files) {
    const names = file.split("/");
    let path = "";
    for (const [depth, name] of names.entries()) {
      const folder = depth < names.length - 1;
      path += folder ? `${name}/` : name;
      if (folder && folders.has(path)) continue;
      if (folder) folders.add(path);
      rows.push({ path, name, depth, folder, entry: !folder && path === entry });
    }
  }
  return rows;
}

// ---- Errors ----

export interface Failure {
  message: string;
  /** The second line, "" for none. */
  secondary: string;
}

const TOO_LARGE = "upload too large (limit 200 MB)";
const TOO_MANY = "too many files (limit 2000)";

// What a path names, as far as an error about its size can come: the app refuses
// a single file of another extension before it looks at its size.
function chosenAs(path: string): string {
  if (/\.zip$/i.test(path)) return "zip";
  return /\.(html?|md|tsx|jsx)$/i.test(path) ? "file" : "folder";
}

// The app's errors with a second line of their own hold it after a line feed.
function split(text: string): Failure {
  const [message = "", ...rest] = text.split("\n");
  return { message, secondary: rest.join("\n") };
}

/** An error of Inspect, about the path chosen. */
export function inspectFailure(text: string, path: string): Failure {
  const failure = split(text);
  if (failure.secondary) return failure;
  const { message } = failure;
  const second = (secondary: string) => ({ message, secondary });
  // The whole messages first: some end as those about one file do.
  switch (message) {
    case TOO_LARGE:
      return second(`Choose a smaller ${chosenAs(path)}.`);
    case TOO_MANY:
      return second("Split it into smaller uploads.");
    case "The folder could not be read":
      return second("Try Choose folder instead.");
    case "This folder is empty":
    case "This zip is empty":
      return second("Nothing to upload.");
    case "Drop one file, one folder or one .zip at a time":
      return second("Several items were dropped.");
  }
  if (message.endsWith(" is not supported")) {
    return second("Upload a .html, .md, .tsx or .jsx file, a folder with an index.html, index.md or index.tsx, or a .zip.");
  }
  if (message.endsWith(" could not be read as a zip")) {
    return second("The archive looks damaged. Try zipping the folder again.");
  }
  if (message.endsWith(" could not be read")) return second("Try choosing the file again.");
  if (message.endsWith(" is empty")) return second("Choose a file with some content.");
  return failure;
}

// What Create says when it refuses what was asked, as opposed to failing to
// store it.
const REFUSALS = [
  /^bad path$/,
  /^title /,
  /^description is too long /,
  /^at most 30 tags$/,
  /^tag "/,
  /^Choose a file, folder or zip to continue$/,
  /^Drop one file, /,
  /^unsafe path in upload: /,
  /^duplicate path in upload: /,
  /^symlinks are not allowed: /,
  /^No index\.html, /,
  /^The folder could not be read$/,
  /^This (folder|zip) is empty$/,
  / is not supported$/,
  / is empty$/,
  / could not be read( as a zip)?$/,
  / looks like a hidden or sensitive file and was not imported$/,
];

/** An error of Create. */
export function createFailure(text: string): Failure {
  const failure = split(text);
  const { message, secondary } = failure;
  if (message === TOO_LARGE || message === TOO_MANY) return { message, secondary: "Try a smaller or simpler upload." };
  if (secondary || REFUSALS.some((pattern) => pattern.test(message))) return failure;
  return { message, secondary: "The server could not store the upload. See the server log." };
}

// ---- Imports of a component ----

const STYLE_SHEET = /\.(css|scss|sass|less|styl)$/i;

/**
 * What the viewer will not be able to import, as warnings that stop nothing.
 * Found by the walk the viewer itself uses (spec 10 section 6). Syntax errors
 * have no warning: the viewer shows them.
 */
export async function importWarnings(inspection: ArtifactInspection): Promise<string[]> {
  const { kind, entry, source, sources, sourcesOmitted } = inspection;
  // Without all the scripts, files that are there would be reported missing.
  if (kind !== "tsx" || sourcesOmitted) return [];
  const texts = new Map(sources.map((file) => [file.path, file.text]));
  const { problems } = await walk(entry, (path) => texts.get(path));
  const warnings = new Set<string>();
  for (const { kind, specifier } of problems) {
    if (kind === "syntax" || specifier === undefined) continue;
    if (STYLE_SHEET.test(specifier)) {
      warnings.add(`CSS imports are not supported: ${specifier}. Use Tailwind classes or inline styles.`);
    } else if (!isRelative(specifier)) {
      warnings.add(`Not in the shared vendor: ${specifier}. Available: ${VENDOR_MODULES.join(", ")}`);
    } else if (source === "file") {
      warnings.add(`Relative imports need a folder or zip upload: ${specifier}`);
    } else {
      warnings.add(`Not found in this folder or zip: ${specifier}`);
    }
  }
  return [...warnings];
}
