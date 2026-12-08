// Links that the app's own page shows (docs/plan/04-security.md R14): whether a
// link's text claims another destination than its own, and where a bare web
// address in a text ends. The text and the address are untrusted.

export interface Mismatch {
  /** The host the text of the link names, as written there. */
  says: string;
  /** The host the link opens. */
  opens: string;
}

// ---- What a text claims ----

interface Claim {
  /** As written. */
  written: string;
  /** In the form of a parsed address: lower case, punycode. */
  host: string;
  /** "" when the text names none. */
  port: string;
  /** The text is a name with no scheme, "www." or path, so maybe a file's. */
  bare: boolean;
}

// Endings that make a dotted name read as a domain, besides any two letters.
// A name such as "React.memo" or "config.yaml" claims no host.
const ENDINGS = new Set(
  (
    "com org net edu gov mil int info biz name pro mobi asia tel jobs travel app dev page blog cloud tech online site " +
    "shop store xyz top club live news wiki link click help email download support security services solutions " +
    "systems network digital media agency company life world today zone space website web icu vip work works tools " +
    "run codes software money bank finance financial exchange market pay credit loan crypto wallet login account one " +
    "ltd inc llc group team global city center community social chat video photo art design studio game games play " +
    "health care academy school university science education foundation fund gift deals sale host press review guru " +
    "google apple amazon microsoft aws azure youtube meta zip mov map java test example invalid localhost local " +
    "internal onion"
  ).split(" "),
);
// Two letters that end a file name and no domain.
const FILES_ONLY = new Set(["js", "ts", "go", "rb", "kt", "cs", "hs", "ex", "vb"]);
// Endings of both a domain and a file name.
const FILES_TOO = new Set(["md", "sh", "py", "rs", "so", "cc", "pl", "ps", "pm", "mm", "ml", "in", "zip", "mov", "app", "map", "java"]);

// Characters that are not seen, which would otherwise hide a name from here.
const UNSEEN = /[\p{Cf}\p{Default_Ignorable_Code_Point}]/gu;
const DOTS = /[。．｡]/g;

const isIPv4 = (host: string) => /^(\d{1,3}\.){3}\d{1,3}$/.test(host);

function looksLikeHost(host: string): boolean {
  const labels = host.replace(DOTS, ".").replace(/\.$/, "").toLowerCase().split(".");
  if (labels.length === 1) return labels[0] === "localhost";
  if (!labels.every((label) => /^[\p{L}\p{M}\p{N}_-]+$/u.test(label))) return false;
  if (isIPv4(labels.join("."))) return true;
  const ending = labels[labels.length - 1]!;
  if (labels[0] === "www" || ending.startsWith("xn--")) return true;
  // A domain written in another script.
  if (/[^\u0000-\u007f]/.test(ending)) return /^\p{L}[\p{L}\p{M}]+$/u.test(ending);
  if (/^[a-z]{2}$/.test(ending)) return !FILES_ONLY.has(ending);
  return ENDINGS.has(ending);
}

// The host and port of "host[:port]" as an address would have them, or null.
function parsedHost(authority: string): { host: string; port: string } | null {
  try {
    const port = /:(\d{1,5})$/.exec(authority)?.[1] ?? "";
    const url = new URL(`http://${authority}`);
    return { host: url.hostname.replace(/\.$/, ""), port };
  } catch {
    return null;
  }
}

function claim(written: string, authority: string, bare: boolean): Claim | null {
  const parsed = parsedHost(authority);
  return parsed && parsed.host !== "" ? { written, ...parsed, bare } : null;
}

// The host one word of a link's text claims, or null.
function claimOf(word: string): Claim | null {
  const text = word.replace(/^[.:!?*_~=-]+|[.:!?*_~=-]+$/g, "");
  const web = /^(?:(?:https?|ftp|wss?):\/\/|\/\/)([^/?#\\]*)/i.exec(text);
  if (web) {
    const authority = web[1]!.slice(web[1]!.lastIndexOf("@") + 1);
    return claim(authority.replace(/:\d*$/, ""), authority, false);
  }
  const address = text.replace(/^mailto:/i, "");
  const authority = address.split(/[/?#\\]/, 1)[0]!;
  const at = authority.lastIndexOf("@");
  const named = authority.slice(at + 1);
  const host = named.replace(/:\d{1,5}$/, "");
  if (!looksLikeHost(host)) return null;
  return claim(host, named, at < 0 && address === authority && !/^www\./i.test(host));
}

const claims = (text: string): Claim[] =>
  text
    .replace(UNSEEN, "")
    .split(/[\s<>()[\]{}"'`|,;“”‘’«»「」『』（）【】《》、]+/u)
    .flatMap((word) => claimOf(word) ?? []);

// ---- Where an address leads ----

// The domains a mail link writes to.
function mailHosts(url: URL): string[] {
  const lists = [url.pathname, ...["to", "cc", "bcc"].flatMap((name) => url.searchParams.getAll(name))];
  return lists.flatMap((list) => {
    let text = list;
    try {
      text = decodeURIComponent(list);
    } catch {
      // Keep it as written.
    }
    return text.split(",").flatMap((address) => {
      const domain = address.slice(address.lastIndexOf("@") + 1).trim().replace(/>$/, "");
      return domain === "" ? [] : [parsedHost(domain)?.host ?? domain.toLowerCase()];
    });
  });
}

// The last part of the path of an address, decoded.
function fileName(url: URL): string {
  const last = url.pathname.split("/").filter(Boolean).at(-1) ?? "";
  try {
    return decodeURIComponent(last).toLowerCase();
  } catch {
    return last.toLowerCase();
  }
}

/**
 * Whether the text of a link reads as an address or a domain on another host
 * than the one the link opens, or null if it does not. A "www." counts: only
 * the very same host is the same.
 */
export function linkMismatch(text: string, href: string): Mismatch | null {
  let url: URL;
  try {
    url = new URL(href);
  } catch {
    return null;
  }
  const found = claims(text);
  if (found.length === 0) return null;

  if (url.protocol === "mailto:") {
    for (const { written, host } of found) {
      const other = mailHosts(url).find((domain) => domain !== host);
      if (other !== undefined) return { says: written, opens: other };
    }
    return null;
  }
  if (url.protocol !== "http:" && url.protocol !== "https:") return null;

  const opens = url.hostname.replace(/\.$/, "");
  const port = url.port || (url.protocol === "https:" ? "443" : "80");
  // "https://github.com@elsewhere/" reads as the first name and opens the other.
  if (url.username !== "") {
    let user = url.username;
    try {
      user = decodeURIComponent(user);
    } catch {
      // Keep it as written.
    }
    if (looksLikeHost(user)) return { says: user, opens };
  }
  for (const { written, host, port: claimed, bare } of found) {
    // "README.md" as the text of a link to that file names the file.
    const ending = written.slice(written.lastIndexOf(".") + 1).toLowerCase();
    if (bare && FILES_TOO.has(ending) && written.toLowerCase() === fileName(url)) continue;
    if (host !== opens) return { says: written, opens };
    if (claimed !== "" && claimed !== port) return { says: `${written}:${claimed}`, opens: `${opens}:${port}` };
  }
  return null;
}

// ---- Bare addresses ----

const SCHEME = /https?:\/\//iy;
// Where an address written in a text certainly ends.
const END = /[\s<>"`\\|\u0000-\u001f\u007f-\u009f“”«»「」『』。、，（）【】《》]/;
// Punctuation of the sentence or of the markup around it.
const TRAILING = /[?!.,:;*_~'’([{]/;
const CLOSER: Record<string, string> = { ")": "(", "]": "[", "}": "{" };

/**
 * The web address that starts at index at of the text, or null. A closing
 * bracket it did not open ends it, and so does the punctuation after it. The
 * work grows with the length of what is returned and what is cut off it.
 */
export function autolinkAt(text: string, at: number): string | null {
  SCHEME.lastIndex = at;
  const scheme = SCHEME.exec(text);
  // Not in the middle of a word.
  if (!scheme || /[\p{L}\p{N}]$/u.test(text.slice(Math.max(0, at - 2), at))) return null;
  const start = at + scheme[0].length;
  const open: Record<string, number> = { "(": 0, "[": 0, "{": 0 };
  let end = start;
  for (; end < text.length; end++) {
    const char = text[end]!;
    if (END.test(char)) break;
    if (char in open) open[char]!++;
    const opener = CLOSER[char];
    if (opener !== undefined) {
      if (open[opener] === 0) break;
      open[opener]!--;
    }
  }
  while (end > start && TRAILING.test(text[end - 1]!)) end--;
  return end > start ? text.slice(at, end) : null;
}

// ---- Showing where a link goes ----

/**
 * The address of a link as the status line shows it. A long user name in front
 * of the host would push the host out of sight, so it is left out.
 */
export function shownAddress(href: string): string {
  return href.replace(/^(https?:\/\/)[^/?#\\]{33,}@/i, "$1…@");
}
