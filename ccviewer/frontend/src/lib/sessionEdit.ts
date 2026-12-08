// What the controls of a session page make of what is typed and clicked (G5
// items 3, 4 and 6).

import type { Project } from "../mygo.ts";
import { nameKey } from "./sessionFilters.ts";

/** The parts of a comma separated list, without the empty ones. */
export const splitTags = (text: string): string[] => text.split(",").flatMap((part) => part.trim() || []);

/** What the tag input holds: the tags a comma has ended, and what follows. */
export function typedTags(value: string): { add: string[]; rest: string } {
  const comma = value.lastIndexOf(",");
  return comma < 0 ? { add: [], rest: value } : { add: splitTags(value.slice(0, comma)), rest: value.slice(comma + 1) };
}

export const automaticLabel = (derived: string): string => `Automatic (from cwd: ${derived || "none"})`;

/** The projects of the menu that hold the text searched for. */
export function projectChoices(projects: readonly Project[], search: string): Project[] {
  const wanted = nameKey(search);
  return projects.filter((project) => nameKey(project.name).includes(wanted));
}

/** What is asked before an insight is deleted (G5). */
export const deleteInsightConfirm = (kind: string) => ({
  message: `Delete the ${kind}? Generating it again calls the model.`,
  confirmLabel: "Delete",
  cancelIsDefault: true,
});

/** The TL;DR line a summary starts with, and the rest (spec 03 section 7). */
export function summaryParts(content: string): { tldr: string; rest: string } {
  const text = content.trimStart();
  if (!text.startsWith("TL;DR:")) return { tldr: "", rest: content };
  const end = text.indexOf("\n");
  return end < 0 ? { tldr: text.trimEnd(), rest: "" } : { tldr: text.slice(0, end).trimEnd(), rest: text.slice(end + 1) };
}
