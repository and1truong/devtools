// Which addresses a Markdown document may link to or show (spec 09 line 91).
// The text is untrusted: transcripts and artifacts. What is not allowed here
// never becomes a href or a src.
//
// Links: http, https, mailto. Images: http, https, data: of the listed image
// types. Both: relative paths, resolved against the address of the artifact the
// document belongs to, never above it. A document without one (a transcript)
// has no relative paths.

export type LinkTarget =
  /** The web or mail: the shell hands it to the system. */
  | { kind: "web"; href: string }
  /** A file of the artifact. */
  | { kind: "file"; href: string }
  /** A place in the same document. */
  | { kind: "anchor"; href: string };

const NAMED_ENTITIES = new Map<string, string>([
  ["amp", "&"],
  ["lt", "<"],
  ["gt", ">"],
  ["quot", '"'],
  ["apos", "'"],
  ["nbsp", " "],
  ["colon", ":"],
  ["sol", "/"],
  ["bsol", "\\"],
  ["Tab", "\t"],
  ["NewLine", "\n"],
]);

/**
 * Character references: numeric ones and the few names above. The result is
 * only ever text of an element or an attribute, never markup.
 */
export function decodeEntities(text: string): string {
  return text.replace(/&(#[0-9]{1,7}|#[xX][0-9a-fA-F]{1,6}|[A-Za-z][A-Za-z0-9]{1,31});/g, (whole, name: string) => {
    if (name[0] !== "#") return NAMED_ENTITIES.get(name) ?? whole;
    const code = name[1] === "x" || name[1] === "X" ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);
    const valid = code > 0 && code <= 0x10ffff && !(code >= 0xd800 && code <= 0xdfff);
    return valid ? String.fromCodePoint(code) : "�";
  });
}

// Browsers drop or rewrite these inside an address, which would change what it
// names after it was checked.
const UNSAFE = /[\\\u0000-\u001f\u007f-\u009f]/;

const schemeOf = (address: string): string => /^([A-Za-z][A-Za-z0-9+.-]*):/.exec(address)?.[1]?.toLowerCase() ?? "";

// The address a destination names, or null for one that is refused whatever it
// is used for: with a backslash or a control character, or one whose scheme is
// another once its character references are read.
function address(destination: string): { value: string; scheme: string } | null {
  if (UNSAFE.test(destination)) return null;
  const value = decodeEntities(destination).trim();
  if (value === "" || UNSAFE.test(value)) return null;
  const scheme = schemeOf(value);
  if (scheme !== schemeOf(destination.trim())) return null;
  return { value, scheme };
}

function webAddress(value: string): string | null {
  // "http:name" would be read as a host.
  if (!/^https?:\/\/[^/?#]/i.test(value)) return null;
  try {
    const url = new URL(value);
    return url.host ? url.href : null;
  } catch {
    return null;
  }
}

function mailAddress(value: string): string | null {
  if (!/^mailto:[^/]/i.test(value)) return null;
  try {
    return new URL(value).href;
  } catch {
    return null;
  }
}

// A relative path under base, which ends with "/". It is rebuilt from the
// checked segments, so it cannot lead anywhere but below base.
function filePath(value: string, base: string | undefined): string | null {
  if (!base?.endsWith("/")) return null;
  const [, path = "", tail = ""] = /^([^?#]*)([\s\S]*)$/.exec(value) ?? [];
  // From the root of the origin, or another host ("//host").
  if (path.startsWith("/")) return null;
  // A relative reference has no ":" in its first segment.
  if (path.split("/", 1)[0]!.includes(":")) return null;
  const segments: string[] = [];
  let last = "";
  try {
    for (const written of path.split("/")) {
      // Decoded first: "%2e%2e" and "..%2f" are ".." to what serves the file.
      for (const segment of decodeURIComponent(written).split("/")) {
        if (UNSAFE.test(segment)) return null;
        last = segment;
        if (segment === "" || segment === ".") continue;
        if (segment !== "..") segments.push(segment);
        else if (segments.pop() === undefined) return null; // above the artifact
      }
    }
    const folder = segments.length > 0 && (last === "" || last === "." || last === "..");
    const rest = tail.replace(/[^A-Za-z0-9\-._~!$&'()*+,;=:@/?%#]+/gu, (text) => encodeURIComponent(text));
    return base + segments.map(encodeURIComponent).join("/") + (folder ? "/" : "") + rest;
  } catch {
    return null; // a bad escape or a lone surrogate
  }
}

/**
 * The path, below the artifact at base, of the file a "file" link of
 * linkTarget names, as Artifacts.OpenWindow takes it: not escaped, "" for the
 * artifact itself. A query and a fragment are left out. Null for an address
 * that is not below base.
 */
export function artifactFile(href: string, base: string): string | null {
  if (!base.endsWith("/") || !href.startsWith(base)) return null;
  // The path was escaped segment by segment: a "?" or "#" written here starts
  // what follows it, and no "%2F" stands inside a segment.
  const path = href.slice(base.length).split(/[?#]/, 1)[0]!;
  try {
    return decodeURIComponent(path);
  } catch {
    return null;
  }
}

/** Where a link goes, or null if it is removed. */
export function linkTarget(destination: string, base?: string): LinkTarget | null {
  const found = address(destination);
  if (!found) return null;
  const { value, scheme } = found;
  if (value.startsWith("#")) return { kind: "anchor", href: value };
  if (scheme === "") {
    const href = filePath(value, base);
    return href === null ? null : { kind: "file", href };
  }
  const href = scheme === "http" || scheme === "https" ? webAddress(value) : scheme === "mailto" ? mailAddress(value) : null;
  return href === null ? null : { kind: "web", href };
}

const DATA_IMAGE = /^data:image\/(?:png|gif|jpeg|webp|svg\+xml)[;,]/i;

/** The address of an image, or null if it is rejected. */
export function imageSource(destination: string, base?: string): string | null {
  const found = address(destination);
  if (!found) return null;
  const { value, scheme } = found;
  if (scheme === "data") return DATA_IMAGE.test(value) ? value : null;
  if (scheme === "http" || scheme === "https") return webAddress(value);
  if (scheme !== "" || value.startsWith("#")) return null;
  return filePath(value, base);
}

/**
 * Whether an address imageSource allowed is on the web and not a file of the
 * artifact at base. On Windows the files of an artifact have http addresses too.
 */
export function isRemoteImage(src: string, base?: string): boolean {
  return /^https?:/i.test(src) && !(base?.endsWith("/") && src.startsWith(base));
}

/**
 * The ids a "#fragment" link may mean, the likeliest first. Heading ids are
 * "h-" and a slug of the heading; a document usually links to the slug alone.
 */
export function anchorIds(href: string): string[] {
  let fragment = href.replace(/^#/, "");
  try {
    fragment = decodeURIComponent(fragment);
  } catch {
    // Keep it as written.
  }
  fragment = fragment.normalize("NFC");
  if (fragment === "") return [];
  const ids = [`h-${fragment.toLowerCase()}`, `h-${fragment}`];
  if (fragment.startsWith("h-")) ids.push(fragment);
  return [...new Set(ids)];
}
