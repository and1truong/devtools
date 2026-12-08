// What the tool prints (spec 10 sections 4.4, 7 and 8).

import { basename } from "node:path";

import type { Graph } from "./analyze";
import { printable } from "./errors";
import type { Written } from "./output";
import type { Entry } from "./zip";

export function formatSize(bytes: number): string {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

// One line for a problem and one for its hint.
function problemLines(label: string, graph: Graph): string[] {
  return graph.problems.flatMap((p) => [
    `${label} ${printable(p.file)}: ${printable(p.message)}`,
    `hint: ${printable(p.hint)}`,
  ]);
}

const text = (lines: readonly string[]) => lines.map((line) => `${line}\n`).join("");

// Every file that was not copied, by name: the artifact does not have it.
const skippedLines = (skipped: readonly string[]) => skipped.map((path) => `skipped (hidden or sensitive): ${printable(path)}`);

/** The output of --check. */
export function checkReport(graph: Graph, skipped: readonly string[]): string {
  const bare = printable(graph.bare.join(", ")) || "none";
  return text([
    `checked ${graph.files.length} file(s); bare imports: ${bare}`,
    ...(graph.problems.length ? problemLines("FAIL", graph) : ["ok: every import is available"]),
    ...skippedLines(skipped),
  ]);
}

/** The problems of a build, which writes the artifact all the same. */
export function warningReport(graph: Graph): string {
  return text(problemLines("WARNING", graph));
}

/** What was written. */
export function buildReport(
  out: string,
  title: string,
  files: readonly Entry[],
  skipped: readonly string[],
  written: Written,
): string {
  const isVendor = (entry: Entry) => entry.name.startsWith("vendor/");
  const size = (entries: readonly Entry[]) => formatSize(entries.reduce((sum, e) => sum + e.data.length, 0));
  const own = files.filter((e) => !isVendor(e));
  const vendor = files.filter(isVendor);
  const width = Math.max(...own.map((e) => printable(e.name).length));
  return text([
    `Artifact folder: ${printable(out)}`,
    `Title: ${printable(title)}`,
    ...own.map((e) => `  ${printable(e.name).padEnd(width)}  ${formatSize(e.data.length)}`),
    `Vendor: ${vendor.length} files, ${size(vendor)} (vendor/)`,
    `Total: ${files.length} files, ${size(files)}`,
    ...(written.zip ? [`Zip: ${printable(written.zip.path)} (${formatSize(written.zip.size)})`] : []),
    ...skippedLines(skipped),
    "",
    `Next: upload the folder ${printable(basename(out))}/ at /artifacts/new (or re-run with --zip)`,
  ]);
}
