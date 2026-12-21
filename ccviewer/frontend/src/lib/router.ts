// Routes as History API paths (docs/plan/02-architecture.md section 5, spec 01
// §7.2 without the parts out of scope).
//
// MyGo serves index.html for a missing path only when it has no extension, so
// the last segment of every route, once percent-decoded, has no ".". A session
// route therefore leaves out the ".jsonl" of its file.

import type { Source } from "./source.ts";
import { parseWeekKey } from "./weeks.ts";

export interface SessionsQuery {
  /** "YYYY-Www" or "all"; absent for the current week. */
  week?: string;
  tag?: string;
  project?: string;
  show?: "named";
}

export type Route =
  | { page: "sessions"; source: Source; query: SessionsQuery }
  | { page: "session"; source: Source; file: string }
  | { page: "message"; source: Source; file: string; messageId: string }
  | { page: "artifacts"; q: string; tags: string[] }
  | { page: "artifact-new" }
  | { page: "artifact-trash" }
  | { page: "artifact"; id: string };

const SUFFIX = ".jsonl";
const SESSION_ID = /^[A-Za-z0-9_-]{1,100}$/;
const MESSAGE_ID = /^[A-Za-z0-9_-]{1,200}$/;
// Spec 09 section 4.1; "new" and "trash" are pages of their own.
const ARTIFACT_ID = /^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$/;
const RESERVED_IDS = new Set(["new", "trash"]);

// ---- Builders ----

function withQuery(path: string, params: URLSearchParams): string {
  const query = params.toString();
  return query ? `${path}?${query}` : path;
}

/** The path of the session list of a source. Claude Code is at the root. */
export function sessionsPath(source: Source, query: SessionsQuery = {}): string {
  const params = new URLSearchParams();
  if (query.week) params.set("week", query.week);
  if (query.tag) params.set("tag", query.tag);
  if (query.project) params.set("project", query.project);
  if (query.show) params.set("show", query.show);
  return withQuery(source === "devin" ? "/devin" : "/", params);
}

// The segment of a Claude Code session file, or null for a file that is not a
// session.
function sessionSegment(file: string): string | null {
  if (!file.endsWith(SUFFIX)) return null;
  const stem = file.slice(0, -SUFFIX.length);
  if (!SESSION_ID.test(stem.slice(stem.lastIndexOf("/") + 1))) return null;
  try {
    return encodeURIComponent(stem);
  } catch {
    return null; // a lone surrogate
  }
}

export function sessionPath(source: Source, file: string): string | null {
  if (source === "devin") {
    // The id of a Devin session is its own key; it never has a dot.
    return SESSION_ID.test(file) && !file.endsWith(SUFFIX) ? `/devin/s/${encodeURIComponent(file)}` : null;
  }
  const segment = sessionSegment(file);
  return segment === null ? null : `/s/${segment}`;
}

export function messagePath(source: Source, file: string, messageId: string): string | null {
  const session = sessionPath(source, file);
  return session !== null && MESSAGE_ID.test(messageId) ? `${session}/m/${messageId}` : null;
}

export function artifactsPath(q = "", tags: readonly string[] = []): string {
  const params = new URLSearchParams();
  if (q) params.set("q", q);
  for (const tag of tags) params.append("tag", tag);
  return withQuery("/artifacts", params);
}

export const artifactNewPath = (): string => "/artifacts/new";
export const artifactTrashPath = (): string => "/artifacts/trash";

export function artifactPath(id: string): string | null {
  return ARTIFACT_ID.test(id) && !RESERVED_IDS.has(id) ? `/artifacts/${id}` : null;
}

// ---- Parsing ----

export interface Parsed {
  route: Route;
  /** The path the address must be rewritten to, for a legacy form. */
  canonical?: string;
}

function sessionsQuery(params: URLSearchParams): SessionsQuery {
  const query: SessionsQuery = {};
  const week = params.get("week");
  if (week && (week === "all" || parseWeekKey(week))) query.week = week;
  const tag = params.get("tag");
  if (tag) query.tag = tag;
  const project = params.get("project");
  if (project) query.project = project;
  if (params.get("show") === "named") query.show = "named";
  return query;
}

function decode(segment: string): string | null {
  try {
    return decodeURIComponent(segment);
  } catch {
    return null;
  }
}

// The file of a Claude Code session segment. A legacy segment still ends in
// ".jsonl".
function sessionFile(segment: string): { file: string; legacy: boolean } | null {
  const text = decode(segment);
  if (text === null) return null;
  const legacy = text.endsWith(SUFFIX);
  const file = legacy ? text : text + SUFFIX;
  return sessionSegment(file) === null ? null : { file, legacy };
}

/** The screen of an address. An unknown path shows the session list. */
export function parseRoute(pathname: string, search = ""): Parsed {
  const params = new URLSearchParams(search);
  const segments = pathname.split("/").slice(1);
  if (segments.at(-1) === "") segments.pop();
  const source: Source = segments[0] === "devin" ? "devin" : "claude";
  if (source === "devin") segments.shift();
  const unknown: Parsed = { route: { page: "sessions", source, query: {} } };
  const [first, second, third, fourth, ...rest] = segments;

  if (first === undefined) return { route: { page: "sessions", source, query: sessionsQuery(params) } };

  if (first === "s" && second !== undefined && rest.length === 0) {
    if (source === "devin") {
      const id = decode(second);
      if (id === null || !SESSION_ID.test(id) || id.endsWith(SUFFIX)) return unknown;
      if (third === undefined) return { route: { page: "session", source, file: id } };
      if (third === "m" && fourth !== undefined && MESSAGE_ID.test(fourth)) {
        return { route: { page: "message", source, file: id, messageId: fourth } };
      }
      return unknown;
    }
    const session = sessionFile(second);
    if (!session) return unknown;
    const { file, legacy } = session;
    if (third === undefined) {
      return { route: { page: "session", source, file }, ...(legacy && { canonical: sessionPath(source, file)! }) };
    }
    if (third === "m" && fourth !== undefined && MESSAGE_ID.test(fourth)) {
      return {
        route: { page: "message", source, file, messageId: fourth },
        ...(legacy && { canonical: messagePath(source, file, fourth)! }),
      };
    }
    return unknown;
  }

  if (source === "claude" && first === "artifacts" && third === undefined) {
    if (second === undefined) {
      const tags = params.getAll("tag").filter((tag) => tag !== "");
      return { route: { page: "artifacts", q: params.get("q") ?? "", tags } };
    }
    if (second === "new") return { route: { page: "artifact-new" } };
    if (second === "trash") return { route: { page: "artifact-trash" } };
    if (artifactPath(second) !== null) return { route: { page: "artifact", id: second } };
  }

  return unknown;
}

/**
 * The path for an old hash address, "#/artifacts" or "#<session file>", or null
 * for any other fragment. Only the address the page opens with is converted.
 */
export function legacyHashPath(hash: string): string | null {
  if (hash.startsWith("#/")) {
    const rest = hash.slice(1);
    // "#//name" would be read as an address on another host.
    if (rest.startsWith("//") || rest.includes("\\")) return "/";
    const url = new URL(rest, "http://app.invalid");
    const { canonical } = parseRoute(url.pathname, url.search);
    return (canonical ?? url.pathname) + url.search;
  }
  const file = decode(hash.slice(1));
  return file === null ? null : sessionPath("claude", file);
}

// ---- Screens ----

/** Equal for two routes of one screen: a change of filter is not another one. */
export function screenKey(route: Route): string {
  switch (route.page) {
    case "sessions":
      return `sessions:${route.source}`;
    case "session":
      return `session:${route.source}:${route.file}`;
    case "message":
      return `message:${route.source}:${route.file}:${route.messageId}`;
    case "artifact":
      return `artifact:${route.id}`;
    default:
      return route.page;
  }
}

/** The item of the nav rail a route belongs to. */
export function navSection(route: Route): "sessions" | "artifacts" {
  return route.page.startsWith("artifact") ? "artifacts" : "sessions";
}

/**
 * Tells whether the screen that started some work is still the one shown, so
 * that late data does not overwrite another screen.
 */
export function createNavigationTokens() {
  let current = 0;
  return {
    advance(): void {
      current++;
    },
    /** Returns a function that stays true until the next advance. */
    take(): () => boolean {
      const taken = current;
      return () => taken === current;
    },
  };
}

// ---- History ----

export interface BrowserWindow {
  location: { pathname: string; search: string; hash: string };
  history: {
    pushState(data: unknown, unused: string, url: string): void;
    replaceState(data: unknown, unused: string, url: string): void;
  };
  addEventListener(type: "popstate", listener: () => void): void;
}

export interface Location {
  route: Route;
  path: string;
}

// WebKit throws at more than 100 history writes in 10 seconds, which typing
// into a search reaches. A replace that follows another more closely than this
// shows at once and is written later.
export const REPLACE_GAP_MS = 150;

export interface Clock {
  now(): number;
  /** Runs after ms milliseconds; the function returned cancels it. */
  later(run: () => void, ms: number): () => void;
}

const systemClock: Clock = {
  now: () => performance.now(),
  later(run, ms) {
    const timer = setTimeout(run, ms);
    return () => clearTimeout(timer);
  },
};

export function createRouter(win: BrowserWindow, clock: Clock = systemClock) {
  const listeners = new Set<() => void>();
  const screenListeners = new Set<() => void>();
  const tokens = createNavigationTokens();

  // The address that is shown but not written to the history yet.
  let waiting: string | null = null;
  let cancel: (() => void) | undefined;
  let written = -Infinity;
  const drop = (): string | null => {
    const path = waiting;
    cancel?.();
    cancel = undefined;
    waiting = null;
    return path;
  };
  const flush = () => {
    const path = drop();
    if (path === null) return;
    win.history.replaceState(null, "", path);
    written = clock.now();
  };

  // Reads the address, rewriting a legacy one in place.
  const read = (): Location => {
    const { pathname, search, hash } = waiting === null ? win.location : new URL(waiting, "http://app.invalid");
    const { route, canonical } = parseRoute(pathname, search);
    if (canonical === undefined) return { route, path: pathname + search + hash };
    const path = canonical + search + hash;
    win.history.replaceState(null, "", path);
    return { route, path };
  };

  const converted = legacyHashPath(win.location.hash);
  if (converted !== null) win.history.replaceState(null, "", converted);
  let location = read();

  const update = () => {
    const before = screenKey(location.route);
    location = read();
    if (screenKey(location.route) !== before) {
      tokens.advance();
      // At once, not after rendering: what is shown next, such as a toast
      // right after navigate(), belongs to the new screen.
      for (const listener of screenListeners) listener();
    }
    for (const listener of listeners) listener();
  };

  win.addEventListener("popstate", () => {
    // The entry what waits was for is no longer the one shown.
    drop();
    update();
  });

  return {
    /** The same object until the address changes. */
    location: (): Location => location,
    tokens,
    navigate(path: string): void {
      if (path === location.path) return;
      // The entry left behind gets its last address first.
      flush();
      win.history.pushState(null, "", path);
      update();
    },
    /** Changes the address without adding a history entry. */
    replace(path: string): void {
      waiting = path;
      const wait = written + REPLACE_GAP_MS - clock.now();
      if (wait <= 0) flush();
      else cancel ??= clock.later(flush, wait);
      update();
    },
    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
    /** Called when another screen is about to be shown. */
    onScreenChange(listener: () => void): () => void {
      screenListeners.add(listener);
      return () => void screenListeners.delete(listener);
    },
  };
}

export type Router = ReturnType<typeof createRouter>;

// ---- Links ----

export interface LinkClick {
  /** The href attribute as written. */
  href: string;
  /** The address of the page. */
  base: string;
  button: number;
  metaKey: boolean;
  ctrlKey: boolean;
  shiftKey: boolean;
  altKey: boolean;
  target: string;
  download: boolean;
}

export type LinkAction =
  /** Leave the click to the webview. */
  | { kind: "default" }
  | { kind: "block" }
  | { kind: "navigate"; path: string }
  /** Open another app window (Cmd+click, Ctrl+click). */
  | { kind: "window"; path: string }
  /** Open with the system's browser or mail program. */
  | { kind: "external"; url: string };

export function linkAction(click: LinkClick): LinkAction {
  if (click.href.startsWith("#")) return { kind: "default" };
  let url: URL;
  let base: URL;
  try {
    base = new URL(click.base);
    url = new URL(click.href, base);
  } catch {
    return { kind: "block" };
  }
  // URL.origin is "null" for the mygo scheme: compare the parts.
  const internal = url.protocol === base.protocol && url.host === base.host && !url.username && !url.password;
  if (!internal) {
    if (!["http:", "https:", "mailto:"].includes(url.protocol)) return { kind: "block" };
    return click.button === 0 ? { kind: "external", url: url.href } : { kind: "default" };
  }
  if (click.button !== 0 || click.download || (click.target !== "" && click.target !== "_self")) {
    return { kind: "default" };
  }
  const path = url.pathname + url.search + url.hash;
  if (click.metaKey || click.ctrlKey) return { kind: "window", path };
  if (click.shiftKey || click.altKey) return { kind: "default" };
  return { kind: "navigate", path };
}
