// The title of a TSX artifact (spec 10 section 5). The rules for what a file
// says about itself are those of ccviewer/internal/artifacts/titles.go: both
// pass ccviewer/testdata/tsx-titles.json.

const maxTitleRunes = 200;
const maxEntryBytes = 1 << 20;
const maxAtTitleLines = 50;

const fallbackTitle = "TSX artifact";

/**
 * Makes one line of a title found somewhere: control characters are spaces,
 * spaces are collapsed, 200 characters at most.
 */
export function cleanTitle(title: string): string {
  // White_Space is what Go's strings.Fields splits on; "\s" is not.
  const words = title.replace(/\p{Cc}/gu, " ").replace(/\p{Cs}/gu, "");
  const line = words.split(/\p{White_Space}+/u).filter(Boolean).join(" ");
  return Array.from(line).slice(0, maxTitleRunes).join("").trimEnd();
}

// As much of a file as the server reads for a title: the first 1 MiB.
function head(source: string): string {
  if (source.length * 3 <= maxEntryBytes) return source;
  const bytes = new TextEncoder().encode(source);
  return bytes.length <= maxEntryBytes ? source : new TextDecoder().decode(bytes.subarray(0, maxEntryBytes));
}

// "@title X" in a "//", "/*" or " *" comment that starts its line.
const atTitlePattern = /^[ \t]*(?:\/\/+|\/\*+|\*)[ \t]*@title[ \t]+([^\n]*)$/;

function atTitle(source: string): string {
  for (const line of source.split("\n", maxAtTitleLines)) {
    const match = atTitlePattern.exec(line.replace(/\r+$/, ""));
    if (!match) continue;
    const title = cleanTitle(match[1]!.split("*/", 1)[0]!);
    if (title) return title;
  }
  return "";
}

// A name may hold combining marks: Vietnamese written decomposed has them after
// its letters. The space class is that of Go's regexp.
const identifier = String.raw`([\p{L}_$][\p{L}\p{Mn}\p{Mc}\p{N}_$]*)`;
const space = String.raw`[\t\n\f\r ]`;

// The forms of a default export that name the component. A wrapped one, such as
// "export default memo(Chart)", does not.
const defaultExports = [
  String.raw`\bexport${space}+default${space}+(?:async${space}+)?function(?:${space}*\*${space}*|${space}+)${identifier}`,
  String.raw`\bexport${space}+default${space}+(?:abstract${space}+)?class${space}+${identifier}`,
  String.raw`\bexport${space}+default${space}+${identifier}[ \t\r]*(?:;|\n|$)`,
  String.raw`\bexport${space}*\{[^{}]*?${identifier}${space}+as${space}+default\b`,
].map((pattern) => new RegExp(pattern, "u"));

// What those patterns can take for a name and is not one.
const notNames = new Set(
  "abstract async await class extends false function implements new null this true undefined".split(" "),
);

// Names that say nothing about a component.
const genericNames = new Set("app main index component default root page".split(" "));

function exportTitle(source: string): string {
  const code = codeOnly(source);
  let name = "";
  let at = code.length;
  for (const pattern of defaultExports) {
    const match = pattern.exec(code);
    if (match && match.index < at && !notNames.has(match[1]!)) {
      name = match[1]!;
      at = match.index;
    }
  }
  return genericNames.has(name.toLowerCase()) ? "" : splitCapitals(name);
}

// "RampUpDashboard" is "Ramp Up Dashboard", and a run of capitals stays
// together, as in "API Report".
function splitCapitals(name: string): string {
  const runes = Array.from(name);
  let out = "";
  // The last letter or digit, past any combining marks on it.
  let before = "";
  runes.forEach((rune, i) => {
    if (i > 0 && /\p{Lu}/u.test(rune)) {
      if (/[\p{Ll}\p{Nd}]/u.test(before) || (/\p{Lu}/u.test(before) && /\p{Ll}/u.test(runes[i + 1] ?? ""))) {
        out += " ";
      }
    }
    out += rune;
    if (!/\p{M}/u.test(rune)) before = rune;
  });
  return out;
}

// A script with its comments, strings and template literals blanked, so that an
// "export default" quoted in one is not taken for the real one. It is not a
// parser: a quote or "/*" that is never closed, as text inside JSX can have,
// counts as ordinary text.
function codeOnly(source: string): string {
  const parts: string[] = [];
  let kept = 0;
  const blank = (from: number, to: number) => {
    parts.push(source.slice(kept, from), source.slice(from, to).replace(/[^\n]/g, " "));
    kept = to;
  };
  // Once one "/*" has no end, no later one has.
  let openComment = false;
  for (let i = 0; i < source.length; i++) {
    const c = source[i]!;
    if (c === "\\") {
      i++; // an escaped character of a regular expression
    } else if (c === "/" && source[i + 1] === "/") {
      let end = source.indexOf("\n", i);
      if (end < 0) end = source.length;
      blank(i, end);
      i = end - 1;
    } else if (c === "/" && !openComment && source[i + 1] === "*") {
      const end = source.indexOf("*/", i + 2);
      if (end < 0) {
        openComment = true;
        continue;
      }
      blank(i, end + 2);
      i = end + 1;
    } else if (c === '"' || c === "'" || c === "`") {
      const end = closingQuote(source, i);
      if (end > 0) {
        blank(i, end + 1);
        i = end;
      }
    }
  }
  parts.push(source.slice(kept));
  return parts.join("");
}

// Where the string opened at open ends, or -1. Only a template literal goes
// past the end of a line.
function closingQuote(source: string, open: number): number {
  const quote = source[open];
  for (let i = open + 1; i < source.length; i++) {
    const c = source[i];
    if (c === "\\") i++;
    else if (c === quote) return i;
    else if (c === "\n" && quote !== "`") return -1;
  }
  return -1;
}

/**
 * What a component says about itself: the "@title" comment, else the name of
 * the default export. "" for neither.
 */
export function contentTitle(source: string): string {
  const text = head(source).replace(/^﻿/, "");
  return cleanTitle(atTitle(text) || exportTitle(text));
}

/**
 * The title of a packaged artifact, first of: the title asked for, what the
 * source says, the name of the folder or file, "TSX artifact".
 */
export function chooseTitle({ title = "", source, name }: { title?: string; source: string; name: string }): string {
  const base = name.replace(/\.(tsx|jsx|ts)$/i, "");
  return (
    cleanTitle(title) ||
    contentTitle(source) ||
    // "index" says nothing about a component.
    (base.toLowerCase() === "index" ? "" : cleanTitle(base)) ||
    fallbackTitle
  );
}
