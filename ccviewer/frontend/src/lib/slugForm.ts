// The id the create form asks for (spec 09 line 15). The app uses it as it is
// when it has the form of an id, and numbers it when it is taken.

import { fold } from "./fold.ts";

const MAX_SLUG = 60;
// Pages of the app, so never an artifact: the app numbers them.
const RESERVED = new Set(["new", "trash"]);

/**
 * The slug of a title: decomposed, without diacritics, đ as d, lowercase, every
 * run of other characters one hyphen, 60 characters at most. "" for a title
 * with no letter or digit of a to z and 0 to 9.
 */
export function formSlug(title: string): string {
  return fold(title)
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-/, "")
    .slice(0, MAX_SLUG)
    .replace(/-$/, "");
}

/**
 * Where the entry file will be: "items/<id>/<entry>". Without a slug of the
 * title the app takes the name of what was chosen, else "artifact". An id
 * already taken gets a number, which only the app knows.
 */
export function storedPath(title: string, originName: string, entry: string): string {
  const slug = formSlug(title) || formSlug(originName.replace(/\.(html?|md|tsx|jsx|zip)$/i, "")) || "artifact";
  return `items/${RESERVED.has(slug) ? `${slug}-2` : slug}/${entry}`;
}
