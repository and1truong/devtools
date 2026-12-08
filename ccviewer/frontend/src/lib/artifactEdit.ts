// What editing the details of an artifact makes of what is typed (spec 09 lines
// 21 and 65), and the texts of its read-only block.

import type { Artifact, ArtifactPatch, ArtifactTag } from "../mygo.ts";
import { fold, tagKey } from "./fold.ts";

export const MAX_TITLE = 200;
export const MAX_DESCRIPTION = 2000;
export const MAX_TAG = 40;
export const MAX_TAGS = 30;

/** The toast for a tag past the limit (spec 09 line 65). */
export const TOO_MANY_TAGS = "At most 30 tags";

/** The first max characters, counted as the app counts them. */
export function clipChars(text: string, max: number): string {
  const chars = [...text];
  return chars.length > max ? chars.slice(0, max).join("") : text;
}

/**
 * The tag as the app will store it, so that the drawer shows what is saved. The
 * rules are those of normalizeTag in internal/artifacts/validate.go.
 */
export function normalizeTag(tag: string): string {
  let out = "";
  let gap = false;
  // A mark stays only after the character it belongs to.
  let kept = false;
  for (const typed of tag.normalize("NFC")) {
    // One character for one, as Go lowercases: "İ" gives two otherwise.
    for (const char of String.fromCodePoint(typed.toLowerCase().codePointAt(0)!)) {
      if (/[\p{L}\p{Nd}]/u.test(char)) {
        if (gap && out) out += "-";
        gap = false;
        kept = true;
        out += char;
      } else if (kept && /[\p{Mn}\p{Mc}]/u.test(char)) {
        out += char;
      } else {
        gap ||= char === "-" || /\p{White_Space}/u.test(char);
        kept = false;
      }
    }
  }
  return out.normalize("NFC");
}

/**
 * The tags with those typed added, normalized and once each. full tells that
 * some were left out for lack of room.
 */
export function addTags(tags: readonly string[], typed: readonly string[]): { tags: string[]; full: boolean } {
  const out = [...tags];
  const seen = new Set(tags.map(tagKey));
  let full = false;
  for (const text of typed) {
    const tag = clipChars(normalizeTag(text), MAX_TAG);
    if (!tag || seen.has(tagKey(tag))) continue;
    if (out.length >= MAX_TAGS) {
      full = true;
      continue;
    }
    seen.add(tagKey(tag));
    out.push(tag);
  }
  return { tags: out, full };
}

/**
 * The tags a save sends: those chosen, and what is typed in the tag input but
 * not yet confirmed with Enter or a comma, under the same rules. A non-empty
 * error says why what is typed cannot be one of them: the save must then not go
 * ahead without it.
 */
export function withDraft(tags: readonly string[], draft: string): { tags: string[]; error: string } {
  const typed = draft.trim();
  if (!typed) return { tags: [...tags], error: "" };
  if (!normalizeTag(typed)) return { tags: [...tags], error: `tag "${typed}" has no letters or digits` };
  const next = addTags(tags, [typed]);
  return { tags: next.tags, error: next.full ? TOO_MANY_TAGS : "" };
}

export interface TagSuggestion {
  tag: string;
  /** What the list reads: the tag, or "Create" and the tag. */
  label: string;
}

const MAX_SUGGESTIONS = 8;

/**
 * The existing tags that hold what is typed, accents aside, then the offer to
 * make a new one of it. The tags already chosen are left out.
 */
export function tagSuggestions(existing: readonly ArtifactTag[], chosen: readonly string[], typed: string): TagSuggestion[] {
  const tag = clipChars(normalizeTag(typed), MAX_TAG);
  // Something typed that leaves no tag matches nothing.
  if (typed.trim() && !tag) return [];
  const taken = new Set(chosen.map(tagKey));
  const wanted = fold(tag);
  const found = existing
    .filter(({ name }) => !taken.has(tagKey(name)) && fold(name).includes(wanted))
    .slice(0, MAX_SUGGESTIONS)
    .map(({ name }) => ({ tag: name, label: name }));
  const known = taken.has(tagKey(tag)) || existing.some(({ name }) => tagKey(name) === tagKey(tag));
  return tag && !known ? [...found, { tag, label: `Create ${tag}` }] : found;
}

export interface EditForm {
  title: string;
  description: string;
  tags: string[];
}

export const formOf = ({ title, description, tags }: Artifact): EditForm => ({ title, description, tags: [...tags] });

// As the app stores it (spec 09 line 21).
const storedDescription = (text: string) => text.replace(/\r\n?/g, "\n").trim();

const tagSet = (tags: readonly string[]) => tags.map(tagKey).sort().join("\n");

/**
 * The fields of the form that differ from what is stored, and only those: a
 * field left alone must not undo a change made in another window.
 */
export function editPatch(artifact: Artifact, form: EditForm): ArtifactPatch {
  const patch: ArtifactPatch = {};
  const title = form.title.trim();
  if (title !== artifact.title) patch.title = title;
  const description = storedDescription(form.description);
  if (description !== storedDescription(artifact.description)) patch.description = description;
  if (tagSet(form.tags) !== tagSet(artifact.tags)) patch.tags = form.tags;
  return patch;
}

export const isDirty = (patch: ArtifactPatch): boolean => Object.keys(patch).length > 0;

/**
 * What the form and its tag input amount to: the patch a save sends, why it
 * cannot be sent ("" when it can), and whether leaving would lose something
 * typed.
 */
export function pendingEdit(
  artifact: Artifact,
  form: EditForm,
  draft: string,
): { patch: ArtifactPatch; tagError: string; dirty: boolean } {
  const { tags, error } = withDraft(form.tags, draft);
  const patch = editPatch(artifact, { ...form, tags });
  return { patch, tagError: error, dirty: error !== "" || isDirty(patch) };
}

/** 1024-based KB or MB with one decimal (spec 09 line 57). */
export function fileSize(bytes: number): string {
  const kb = (bytes / 1024).toFixed(1);
  // What rounds to 1024.0 KB reads as a megabyte.
  return Number(kb) < 1024 ? `${kb} KB` : `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}

const two = (n: number) => String(n).padStart(2, "0");

/** "YYYY-MM-DD HH:mm" in local time. */
export function createdTime(ms: number): string {
  const d = new Date(ms);
  return `${d.getFullYear()}-${two(d.getMonth() + 1)}-${two(d.getDate())} ${two(d.getHours())}:${two(d.getMinutes())}`;
}
