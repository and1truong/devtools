// The strict Markdown reader (spec 09 line 91): text to a tree, which
// app/Markdown.tsx turns into React elements. Used for transcript messages,
// insights and Markdown artifacts, all untrusted.
//
// There is no node for raw HTML: a tag is text like any other. Every address
// goes through urls.ts while the tree is built, so the tree holds none that is
// not allowed.
//
// Read: "#" headings, fenced code, block quotes, tables, nested lists and task
// lists, horizontal rules, emphasis, strikethrough, code spans, links, images,
// "<address>" links, hard breaks, and with the autolink option bare web
// addresses. Not read: indented code, headings underlined with "=" or "-",
// reference links.
//
// A transcript or a document may be large and may be anything, so the work
// grows with the length of the text only and the nesting is limited.

import { autolinkAt } from "../links.ts";
import { decodeEntities, imageSource, isRemoteImage, type LinkTarget, linkTarget } from "./urls.ts";

export type Inline =
  /** A "\n" in it is a line break of the source, shown as a space. */
  | { type: "text"; text: string }
  | { type: "break" }
  | { type: "code"; text: string }
  | { type: "strong" | "em" | "del"; children: Inline[] }
  /** A null target is a removed link: its text only. */
  | { type: "link"; target: LinkTarget | null; title: string; children: Inline[] }
  /**
   * A null src is a rejected image: its alt text only. A remote one is on the
   * web, and the app's page does not load it (R14).
   */
  | { type: "image"; src: string | null; title: string; alt: string; remote?: true };

export type Align = "left" | "center" | "right" | null;

export interface ListItem {
  /** Done or not, for an item of a task list; null for any other. */
  task: boolean | null;
  children: Block[];
}

export type Block =
  | { type: "heading"; level: number; id: string; children: Inline[] }
  | { type: "paragraph"; children: Inline[] }
  | { type: "code"; lang: string; text: string }
  | { type: "quote"; children: Block[] }
  /** The paragraphs of a tight list are shown without space around them. */
  | { type: "list"; ordered: boolean; start: number; tight: boolean; items: ListItem[] }
  | { type: "table"; align: Align[]; head: Inline[][]; rows: Inline[][][] }
  | { type: "rule" };

export interface Heading {
  level: number;
  /** The id of the element: "h-" and a slug of the text. */
  id: string;
  text: string;
}

export interface MarkdownDoc {
  blocks: Block[];
  /** Every heading in order, for a table of contents. */
  headings: Heading[];
}

export interface MarkdownOptions {
  /** AppInfo.ArtifactURL(id) of the artifact whose document this is. */
  base?: string;
  /** Makes links of bare web addresses; for transcripts, not for artifacts. */
  autolink?: boolean;
}

interface Context {
  base: string | undefined;
  autolink: boolean;
  headings: Heading[];
  ids: Set<string>;
  /** The next number to try for a heading text used before. */
  next: Map<string, number>;
}

// Quotes and lists deeper than this are read as text.
const MAX_DEPTH = 16;
// Emphasis deeper than this stays as written.
const MAX_INLINE_DEPTH = 32;
const MAX_COLUMNS = 64;

export function parseMarkdown(source: string, options: MarkdownOptions = {}): MarkdownDoc {
  const lines = source.replace(/\r\n?/g, "\n").replace(/\u0000/g, "�").split("\n").map(expandTabs);
  const context: Context = {
    base: options.base,
    autolink: options.autolink ?? false,
    headings: [],
    ids: new Set(),
    next: new Map(),
  };
  return { blocks: parseBlocks(lines, context, 0), headings: context.headings };
}

/** The text a reader sees, without any markup. */
export function plainText(nodes: Inline[]): string {
  return nodes
    .map((node) => {
      switch (node.type) {
        case "text":
        case "code":
          return node.text;
        case "break":
          return " ";
        case "image":
          return node.alt;
        default:
          return plainText(node.children);
      }
    })
    .join("");
}

// ---- Blocks ----

// Tabs of the indentation, to the next multiple of 4.
function expandTabs(line: string): string {
  const indent = /^[ \t]*/.exec(line)![0];
  if (!indent.includes("\t")) return line;
  let width = 0;
  for (const char of indent) width += char === "\t" ? 4 - (width % 4) : 1;
  return " ".repeat(width) + line.slice(indent.length);
}

const isBlank = (line: string) => line.trim() === "";
const indentOf = (line: string) => /^ */.exec(line)![0].length;

interface Fence {
  indent: number;
  marks: string;
  lang: string;
}

function fenceStart(line: string): Fence | null {
  const match = /^( {0,3})(`{3,}|~{3,})([\s\S]*)$/.exec(line);
  if (!match) return null;
  const [, indent, marks, info] = match as unknown as [string, string, string, string];
  if (marks[0] === "`" && info.includes("`")) return null;
  return { indent: indent.length, marks, lang: decodeEntities(info.trim().split(/\s/, 1)[0] ?? "") };
}

function fenceEnd(line: string, fence: Fence): boolean {
  const text = line.trim();
  return indentOf(line) <= 3 && text.length >= fence.marks.length && text === fence.marks[0]!.repeat(text.length);
}

// The fence left open after line.
function fenceAfter(open: Fence | null, line: string): Fence | null {
  if (open) return fenceEnd(line, open) ? null : open;
  return fenceStart(line);
}

const headingStart = (line: string) => /^ {0,3}(#{1,6})(?=[ \t]|$)/.exec(line);

function isRule(line: string): boolean {
  return indentOf(line) <= 3 && /^(?:-{3,}|\*{3,}|_{3,})$/.test(line.replace(/[ \t]+/g, ""));
}

const isQuote = (line: string) => /^ {0,3}>/.test(line);

interface Marker {
  indent: number;
  marker: string;
  ordered: boolean;
  /** "-", "+" or "*", or the "." or ")" after a number. */
  kind: string;
  /** The column the content of the item starts at. */
  content: number;
}

function listMarker(line: string): Marker | null {
  const match = /^( {0,3})([-+*]|[0-9]{1,9}[.)])([ \t]+|$)/.exec(line);
  if (!match) return null;
  const [, indent, marker, spaces] = match as unknown as [string, string, string, string];
  const ordered = marker.length > 1;
  const gap = spaces.length >= 1 && spaces.length <= 4 ? spaces.length : 1;
  return {
    indent: indent.length,
    marker,
    ordered,
    kind: marker.slice(-1),
    content: indent.length + marker.length + gap,
  };
}

function splitRow(line: string): string[] {
  let text = line.trim();
  if (text.startsWith("|")) text = text.slice(1);
  const cells: string[] = [];
  let cell = "";
  for (let i = 0; i < text.length; i++) {
    const char = text[i]!;
    if (char === "\\" && text[i + 1] === "|") {
      cell += "|";
      i++;
    } else if (char === "|") {
      cells.push(cell.trim());
      cell = "";
    } else {
      cell += char;
    }
  }
  // Nothing follows a closing "|".
  if (cell.trim() !== "") cells.push(cell.trim());
  return cells;
}

// The columns of the table that starts at line i, or null if none does.
function tableStart(lines: string[], i: number): { head: string[]; align: Align[] } | null {
  const first = lines[i]!;
  const second = lines[i + 1];
  if (second === undefined || !first.includes("|") || !second.includes("|") || indentOf(second) > 3) return null;
  const marks = splitRow(second);
  if (marks.length === 0 || marks.length > MAX_COLUMNS || !marks.every((mark) => /^:?-+:?$/.test(mark))) return null;
  const head = splitRow(first);
  if (head.length !== marks.length) return null;
  const align = marks.map((mark): Align => {
    const left = mark.startsWith(":");
    const right = mark.endsWith(":");
    return left && right ? "center" : right ? "right" : left ? "left" : null;
  });
  return { head, align };
}

// Whether line i ends a paragraph before it.
function interrupts(lines: string[], i: number): boolean {
  const line = lines[i]!;
  if (fenceStart(line) || headingStart(line) || isRule(line) || isQuote(line)) return true;
  const marker = listMarker(line);
  // "1999. A year." inside a paragraph starts no list.
  if (marker && !isBlank(line.slice(marker.content)) && (!marker.ordered || parseInt(marker.marker, 10) === 1)) return true;
  return tableStart(lines, i) !== null;
}

// Whether a line without the marks of its container may continue the one above.
const isText = (line: string) => !isBlank(line) && !fenceStart(line) && !headingStart(line) && !isRule(line);

function parseBlocks(lines: string[], context: Context, depth: number): Block[] {
  const blocks: Block[] = [];
  const nest = depth < MAX_DEPTH;
  let i = 0;
  while (i < lines.length) {
    const line = lines[i]!;
    if (isBlank(line)) {
      i++;
      continue;
    }

    const fence = fenceStart(line);
    if (fence) {
      const content: string[] = [];
      for (i++; i < lines.length && !fenceEnd(lines[i]!, fence); i++) {
        content.push(lines[i]!.slice(Math.min(fence.indent, indentOf(lines[i]!))));
      }
      i++; // the closing fence, if there is one
      blocks.push({ type: "code", lang: fence.lang, text: content.join("\n") });
      continue;
    }

    const heading = headingStart(line);
    if (heading) {
      blocks.push(parseHeading(heading[1]!.length, line.slice(heading[0].length), context));
      i++;
      continue;
    }

    if (isRule(line)) {
      blocks.push({ type: "rule" });
      i++;
      continue;
    }

    if (nest && isQuote(line)) {
      const inner: string[] = [];
      let open: Fence | null = null;
      for (; i < lines.length; i++) {
        const next = lines[i]!;
        let content: string;
        if (isQuote(next)) content = next.replace(/^ {0,3}> ?/, "");
        else if (!open && !isBlank(next) && isText(inner[inner.length - 1]!) && !interrupts(lines, i)) content = next.trimStart();
        else break;
        inner.push(content);
        open = fenceAfter(open, content);
      }
      blocks.push({ type: "quote", children: parseBlocks(inner, context, depth + 1) });
      continue;
    }

    const marker = nest ? listMarker(line) : null;
    if (marker) {
      i = parseList(lines, i, marker, blocks, context, depth);
      continue;
    }

    const table = tableStart(lines, i);
    if (table) {
      const width = table.align.length;
      const cells = (row: string[]) =>
        Array.from({ length: width }, (_, column) => parseInline(row[column] ?? "", context));
      const rows: Inline[][][] = [];
      const head = cells(table.head);
      for (i += 2; i < lines.length; i++) {
        const row = lines[i]!;
        if (!row.includes("|") || fenceStart(row) || headingStart(row) || isQuote(row) || listMarker(row)) break;
        rows.push(cells(splitRow(row)));
      }
      blocks.push({ type: "table", align: table.align, head, rows });
      continue;
    }

    const text = [line.trimStart()];
    for (i++; i < lines.length && !isBlank(lines[i]!) && !interrupts(lines, i); i++) text.push(lines[i]!.trimStart());
    blocks.push({ type: "paragraph", children: parseInline(text.join("\n").trimEnd(), context) });
  }
  return blocks;
}

function parseHeading(level: number, rest: string, context: Context): Block {
  let text = rest.trim();
  // A closing run of "#", set off by a space, is not part of the heading.
  let end = text.length;
  while (end > 0 && text[end - 1] === "#") end--;
  if (end === 0 || text[end - 1] === " " || text[end - 1] === "\t") text = text.slice(0, end).trimEnd();

  const children = parseInline(text, context);
  const label = plainText(children).replace(/\s+/g, " ").trim();
  const slug = label
    .normalize("NFC")
    .toLowerCase()
    .replace(/[^\p{L}\p{M}\p{N}\p{Pc} -]/gu, "")
    .trim()
    .replace(/ /g, "-");
  const base = `h-${slug || "section"}`;
  let id = base;
  let number = context.next.get(base) ?? 1;
  while (context.ids.has(id)) id = `${base}-${number++}`;
  context.next.set(base, number);
  context.ids.add(id);
  context.headings.push({ level, id, text: label });
  return { type: "heading", level, id, children };
}

// Reads the list that starts at line i and returns the line after it.
function parseList(lines: string[], i: number, first: Marker, blocks: Block[], context: Context, depth: number): number {
  const items: ListItem[] = [];
  let tight = true;
  const list: Block = {
    type: "list",
    ordered: first.ordered,
    start: first.ordered ? parseInt(first.marker, 10) : 1,
    tight,
    items,
  };
  blocks.push(list);

  let marker: Marker | null = first;
  while (marker) {
    const current: Marker = marker;
    // Part of this item: indented to its content, or a list nested under it,
    // which is often indented less than that.
    const belongs = (line: string) => {
      const indent = indentOf(line);
      return indent >= current.content || (indent >= current.indent + 2 && listMarker(line.trimStart()) !== null);
    };
    const content = [lines[i]!.slice(current.content)];
    let open = fenceAfter(null, content[0]!);
    let blank = false;
    for (i++; i < lines.length; i++) {
      const line = lines[i]!;
      let text: string;
      if (isBlank(line)) {
        let next = i + 1;
        while (next < lines.length && isBlank(lines[next]!)) next++;
        if (next === lines.length || !belongs(lines[next]!)) break;
        for (; i < next; i++) content.push("");
        i--;
        blank = true;
        continue;
      } else if (belongs(line)) {
        text = line.slice(Math.min(indentOf(line), current.content));
      } else if (!open && isText(content[content.length - 1]!) && !listMarker(line) && !interrupts(lines, i)) {
        text = line.trimStart();
      } else {
        break;
      }
      content.push(text);
      open = fenceAfter(open, text);
    }

    const task = /^\[([ xX])\](?:[ \t]+|$)/.exec(content[0]!);
    if (task) content[0] = content[0]!.slice(task[0].length);
    const children = parseBlocks(content, context, depth + 1);
    items.push({ task: task ? task[1] !== " " : null, children });
    if (blank && children.length > 1) tight = false;

    // The next item, possibly after blank lines.
    let next = i;
    while (next < lines.length && isBlank(lines[next]!)) next++;
    const line = lines[next];
    marker = line === undefined || isRule(line) ? null : listMarker(line);
    if (marker && (marker.ordered !== first.ordered || marker.kind !== first.kind)) marker = null;
    if (marker) {
      if (next > i) tight = false;
      i = next;
    }
  }
  list.tight = tight;
  return i;
}

// ---- Inline ----

interface Item {
  prev: Item | null;
  next: Item | null;
  value: Inline;
  /** How deep the value is nested. */
  depth: number;
}

// A run of "*", "_" or "~" that may open or close emphasis.
interface Delimiter {
  prev: Delimiter | null;
  next: Delimiter | null;
  order: number;
  item: Item;
  char: string;
  count: number;
  length: number;
  opens: boolean;
  closes: boolean;
}

interface Bracket {
  item: Item;
  image: boolean;
  /** The top of the delimiter stack when it was opened. */
  delimiters: Delimiter | null;
}

// Characters that mean nothing in a line; with autolink, an "h" may.
const PLAIN = /[^\\\n&`<![\]*_~]+/y;
const PLAIN_AUTOLINK = /[^\\\n&`<![\]*_~hH]+/y;
const PUNCTUATION = /[\p{P}\p{S}]/u;
const SPACE = /\s/u;
const ASCII_PUNCTUATION = /[!-/:-@[-`{-~]/;

function characterBefore(text: string, at: number): string {
  if (at === 0) return "\n";
  const low = text.charCodeAt(at - 1);
  if (low >= 0xdc00 && low <= 0xdfff && at >= 2) return String.fromCodePoint(text.codePointAt(at - 2)!);
  return text[at - 1]!;
}

const characterAt = (text: string, at: number) => (at >= text.length ? "\n" : String.fromCodePoint(text.codePointAt(at)!));

const sticky = (pattern: RegExp, text: string, at: number) => {
  pattern.lastIndex = at;
  return pattern.exec(text);
};

function parseInline(text: string, context: Context): Inline[] {
  const head: Item = { prev: null, next: null, value: { type: "text", text: "" }, depth: 0 };
  let tail = head;
  const append = (value: Inline, depth = 0): Item => {
    const item: Item = { prev: tail, next: null, value, depth };
    tail.next = item;
    tail = item;
    return item;
  };
  let buffer = "";
  const flush = () => {
    if (buffer !== "") append({ type: "text", text: buffer });
    buffer = "";
  };

  let top: Delimiter | null = null;
  let order = 0;
  const brackets: Bracket[] = [];
  // Link brackets below this place are inside another link's text: they open none.
  let noLinks = 0;

  // The runs of backticks by length, so that the search for the closing run of
  // each does not read the rest of the text again.
  const ticks = new Map<number, number[]>();
  for (const run of text.matchAll(/`+/g)) {
    const places = ticks.get(run[0].length);
    if (places) places.push(run.index);
    else ticks.set(run[0].length, [run.index]);
  }
  const used = new Map<number, number>();
  const closingTicks = (length: number, after: number): number => {
    const places = ticks.get(length) ?? [];
    let index = used.get(length) ?? 0;
    while (index < places.length && places[index]! < after) index++;
    used.set(length, index);
    return places[index] ?? -1;
  };

  let i = 0;
  while (i < text.length) {
    const char = text[i]!;

    if (char === "\\") {
      const next = text[i + 1];
      if (next === "\n") {
        flush();
        append({ type: "break" });
        i += 2;
      } else if (next !== undefined && ASCII_PUNCTUATION.test(next)) {
        buffer += next;
        i += 2;
      } else {
        buffer += char;
        i++;
      }
    } else if (char === "\n") {
      const hard = buffer.endsWith("  ");
      buffer = buffer.trimEnd();
      // Each line apart: reading the end of one long growing string again and
      // again would take time with its square.
      flush();
      append(hard ? { type: "break" } : { type: "text", text: "\n" });
      i++;
    } else if (char === "&") {
      const entity = sticky(/&(?:#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});/y, text, i);
      buffer += entity ? decodeEntities(entity[0]) : char;
      i += entity ? entity[0].length : 1;
    } else if (char === "`") {
      const length = sticky(/`+/y, text, i)![0].length;
      const close = closingTicks(length, i + length);
      if (close < 0) {
        buffer += text.slice(i, i + length);
        i += length;
      } else {
        let code = text.slice(i + length, close).replace(/\n/g, " ");
        if (code.startsWith(" ") && code.endsWith(" ") && code.trim() !== "") code = code.slice(1, -1);
        flush();
        append({ type: "code", text: code });
        i = close + length;
      }
    } else if (char === "<") {
      const link = sticky(/<((?:https?:\/\/|mailto:)[^\s<>]*)>/iy, text, i);
      if (link) {
        const url = link[1]!;
        flush();
        append({ type: "link", target: linkTarget(url), title: "", children: [{ type: "text", text: url }] }, 1);
        i += link[0].length;
      } else {
        buffer += char;
        i++;
      }
    } else if (char === "[" || (char === "!" && text[i + 1] === "[")) {
      const image = char === "!";
      flush();
      const item = append({ type: "text", text: image ? "![" : "[" });
      brackets.push({ item, image, delimiters: top });
      i += image ? 2 : 1;
    } else if (char === "]") {
      const opener = brackets.pop();
      const active = opener && (opener.image || brackets.length >= noLinks);
      noLinks = Math.min(noLinks, brackets.length);
      const end = active ? linkTail(text, i + 1) : null;
      if (!opener || !end) {
        buffer += char;
        i++;
        continue;
      }
      flush();
      top = emphasize(top, opener.delimiters);
      // What follows the bracket becomes the content of the link.
      const children: Inline[] = [];
      let depth = 0;
      for (let item = opener.item.next; item; item = item.next) {
        children.push(item.value);
        depth = Math.max(depth, item.depth);
      }
      tail = opener.item.prev!;
      tail.next = null;
      if (opener.image) {
        const src = imageSource(end.destination, context.base);
        append({
          type: "image",
          src,
          title: end.title,
          alt: plainText(children),
          ...(src !== null && isRemoteImage(src, context.base) && { remote: true as const }),
        });
      } else {
        append(
          {
            type: "link",
            target: linkTarget(end.destination, context.base),
            title: end.title,
            children: merge(withoutLinks(children)),
          },
          depth + 1,
        );
        noLinks = brackets.length;
      }
      i = end.end;
    } else if (char === "*" || char === "_" || char === "~") {
      let length = 1;
      while (text[i + length] === char) length++;
      const run = text.slice(i, i + length);
      const before = characterBefore(text, i);
      const after = characterAt(text, i + length);
      const left = !SPACE.test(after) && (!PUNCTUATION.test(after) || SPACE.test(before) || PUNCTUATION.test(before));
      const right = !SPACE.test(before) && (!PUNCTUATION.test(before) || SPACE.test(after) || PUNCTUATION.test(after));
      let opens = left;
      let closes = right;
      if (char === "_") {
        opens = left && (!right || PUNCTUATION.test(before));
        closes = right && (!left || PUNCTUATION.test(after));
      }
      // Only "~~" strikes through: a single "~" often means "about".
      if (char === "~" && length !== 2) opens = closes = false;
      if (opens || closes) {
        flush();
        const delimiter: Delimiter = {
          prev: top,
          next: null,
          order: order++,
          item: append({ type: "text", text: run }),
          char,
          count: length,
          length,
          opens,
          closes,
        };
        if (top) top.next = delimiter;
        top = delimiter;
      } else {
        buffer += run;
      }
      i += length;
    } else if (context.autolink && (char === "h" || char === "H")) {
      const url = autolinkAt(text, i);
      const target = url === null ? null : linkTarget(url);
      if (url !== null && target?.kind === "web") {
        flush();
        append({ type: "link", target, title: "", children: [{ type: "text", text: url }] }, 1);
      } else {
        // All of a refused address is text: looking again inside it would take
        // time with the square of its length.
        buffer += url ?? char;
      }
      i += url?.length ?? 1;
    } else {
      // Up to the next character that can mean something.
      const plain = sticky(context.autolink ? PLAIN_AUTOLINK : PLAIN, text, i)?.[0] ?? char;
      buffer += plain;
      i += plain.length;
    }
  }
  flush();
  emphasize(top, null);

  const nodes: Inline[] = [];
  for (let item = head.next; item; item = item.next) nodes.push(item.value);
  return merge(nodes);

  // Pairs the delimiters above bottom (the algorithm of CommonMark) and returns
  // the new top of the stack, which is bottom.
  function emphasize(from: Delimiter | null, bottom: Delimiter | null): Delimiter | null {
    const floor = bottom?.order ?? -1;
    let current: Delimiter | null = null;
    for (let d = from; d && d.order > floor; d = d.prev) current = d;
    // For each sort of closer, the delimiters at or below which none opens it.
    const searched = new Map<string, number>();
    const remove = (d: Delimiter) => {
      if (d.prev) d.prev.next = d.next;
      if (d.next) d.next.prev = d.prev;
    };
    while (current) {
      const closer: Delimiter = current;
      if (!closer.closes) {
        current = closer.next;
        continue;
      }
      const sort = `${closer.char}${closer.opens}${closer.length % 3}`;
      const limit = Math.max(floor, searched.get(sort) ?? -1);
      let opener = closer.prev;
      while (opener && opener.order > limit) {
        const odd =
          closer.char !== "~" &&
          (closer.opens || opener.closes) &&
          closer.length % 3 !== 0 &&
          (opener.length + closer.length) % 3 === 0;
        if (opener.char === closer.char && opener.opens && !odd) break;
        opener = opener.prev;
      }
      if (!opener || opener.order <= limit) {
        searched.set(sort, closer.prev?.order ?? -1);
        if (!closer.opens) remove(closer);
        current = closer.next;
        continue;
      }

      const children: Inline[] = [];
      let depth = 0;
      for (let item = opener.item.next; item && item !== closer.item; item = item.next) {
        children.push(item.value);
        depth = Math.max(depth, item.depth);
      }
      if (depth >= MAX_INLINE_DEPTH) {
        // Any opener further down would hold this content too.
        closer.prev = bottom;
        if (bottom) bottom.next = closer;
        current = closer.next;
        continue;
      }
      const use = closer.char === "~" || (closer.count >= 2 && opener.count >= 2) ? 2 : 1;
      const type = closer.char === "~" ? "del" : use === 2 ? "strong" : "em";
      const wrapped: Item = {
        prev: opener.item,
        next: closer.item,
        value: { type, children: merge(children) },
        depth: depth + 1,
      };
      opener.item.next = wrapped;
      closer.item.prev = wrapped;
      // Delimiters in between are text now.
      opener.next = closer;
      closer.prev = opener;

      for (const d of [opener, closer]) {
        d.count -= use;
        d.item.value = { type: "text", text: d.char.repeat(d.count) };
      }
      if (opener.count === 0) {
        unlink(opener.item);
        remove(opener);
      }
      if (closer.count === 0) {
        unlink(closer.item);
        remove(closer);
        current = closer.next;
      }
    }
    if (bottom) bottom.next = null;
    return bottom;
  }

  function unlink(item: Item): void {
    item.prev!.next = item.next;
    if (item.next) item.next.prev = item.prev;
    else tail = item.prev!;
  }
}

// Joins neighbouring texts and drops empty ones.
function merge(nodes: Inline[]): Inline[] {
  const merged: Inline[] = [];
  let text = "";
  for (const node of nodes) {
    if (node.type === "text") {
      text += node.text;
      continue;
    }
    if (text !== "") merged.push({ type: "text", text });
    text = "";
    merged.push(node);
  }
  if (text !== "") merged.push({ type: "text", text });
  return merged;
}

// A link holds no other link.
function withoutLinks(nodes: Inline[]): Inline[] {
  return nodes.flatMap((node): Inline[] => {
    if (node.type === "link") return withoutLinks(node.children);
    if (node.type === "strong" || node.type === "em" || node.type === "del") {
      return [{ type: node.type, children: withoutLinks(node.children) }];
    }
    return [node];
  });
}

// The "(destination "title")" after the "]" of a link, from its "(".
function linkTail(text: string, at: number): { destination: string; title: string; end: number } | null {
  if (text[at] !== "(") return null;
  const skip = (from: number) => {
    while (text[from] === " " || text[from] === "\n" || text[from] === "\t") from++;
    return from;
  };
  let i = skip(at + 1);
  let destination: string;
  if (text[i] === "<") {
    const match = sticky(/<([^<>\n]*)>/y, text, i);
    if (!match) return null;
    destination = match[1]!;
    i += match[0].length;
  } else {
    const start = i;
    let open = 0;
    for (; i < text.length; i++) {
      const char = text[i]!;
      if (char <= " ") break;
      if (char === "\\" && (text[i + 1] ?? " ") > " ") i++;
      else if (char === "(") {
        if (++open > 32) return null;
      } else if (char === ")") {
        if (open === 0) break;
        open--;
      }
    }
    if (open !== 0) return null;
    destination = text.slice(start, i);
  }

  let title = "";
  let next = skip(i);
  const quote = text[next];
  if (next > i && (quote === '"' || quote === "'" || quote === "(")) {
    const close = quote === "(" ? ")" : quote;
    let end = next + 1;
    for (; end < text.length && text[end] !== close; end++) {
      if (text[end] === "\\") end++;
      else if (quote === "(" && text[end] === "(") return null;
    }
    if (end >= text.length) return null;
    title = decodeEntities(text.slice(next + 1, end).replace(/\\([!-/:-@[-`{-~])/g, "$1"));
    next = skip(end + 1);
  }
  return text[next] === ")" ? { destination, title, end: next + 1 } : null;
}
