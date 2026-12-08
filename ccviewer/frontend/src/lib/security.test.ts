// Static checks of the frontend (docs/plan/04-security.md R3, R6 and R7). The
// pages are trusted: they call the bound Go methods, so no string may become
// markup or code in them, and nothing another frame posts to them may be heard.
// They open no window themselves: an external link goes through
// AppInfo.OpenExternal, so that the question a window asks about a link is
// only ever about a page that is not the app's.

import { describe, expect, test } from "bun:test";
import { existsSync, readdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";

const frontend = resolve(import.meta.dir, "../..");
const sources = join(frontend, "src");

const forbidden: [string, RegExp][] = [
  ["dangerouslySetInnerHTML", /dangerouslySetInnerHTML/],
  ["innerHTML", /\binnerHTML\b/],
  ["outerHTML", /\bouterHTML\b/],
  ["insertAdjacentHTML", /\binsertAdjacentHTML\b/],
  ["setHTMLUnsafe", /\bsetHTMLUnsafe\b|\bparseHTMLUnsafe\b/],
  ["createContextualFragment", /\bcreateContextualFragment\b/],
  ["document.write", /\bdocument\s*\.\s*write(ln)?\b/],
  ["eval", /\beval\s*\(/],
  ["new Function", /\bnew\s+Function\b|\bFunction\s*\(/],
  ["a timer given a string", /\bset(Timeout|Interval)\s*\(\s*["'`]/],
  ["a message listener", /addEventListener\s*\(\s*["'`]message(error)?["'`]/],
  ["onmessage", /\bonmessage\b|\bonMessage\s*=/],
  ["window.open", /\b(window|self|globalThis|top|parent|frames)\s*(\?\.|\.)\s*open\b|\b(window|globalThis)\s*(\?\.)?\s*\[\s*["'`]open["'`]/],
  // Any mention: as an attribute, a property or the argument of a call.
  ["target=_blank", /_blank\b/i],
];

function uses(code: string): string[] {
  return forbidden.filter(([, pattern]) => pattern.test(code)).map(([name]) => name);
}

const isCode = (path: string) => /\.(ts|tsx|js|jsx|mjs)$/.test(path) && !/\.test\.tsx?$/.test(path);

function walk(dir: string): string[] {
  return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
    const path = join(dir, entry.name);
    return entry.isDirectory() ? walk(path) : isCode(path) ? [path] : [];
  });
}

// Every source file of the frontend, with the files outside src it imports.
function allSources(): string[] {
  const files = new Set(walk(sources));
  for (const file of files) {
    // A Set visits what is added while it is iterated.
    for (const [, specifier] of readFileSync(file, "utf8").matchAll(/(?:from|import)\s*\(?\s*["'](\.[^"']+)["']/g)) {
      const base = resolve(dirname(file), specifier!);
      const found = [base, `${base}.ts`, `${base}.tsx`, join(base, "index.ts")].find(
        (path) => existsSync(path) && statSync(path).isFile(),
      );
      if (found && isCode(found)) files.add(found);
    }
  }
  return [...files];
}

describe("R3 and R7", () => {
  test("no source turns a string into markup or code, listens for messages or opens a window", () => {
    const files = allSources();
    expect(files.map((f) => relative(sources, f))).toContain("app/Shell.tsx");
    const found = files.flatMap((file) => uses(readFileSync(file, "utf8")).map((name) => `${relative(frontend, file)}: ${name}`));
    expect(found).toEqual([]);
  });

  test("the check can fail", () => {
    for (const code of [
      "<div dangerouslySetInnerHTML={{ __html: x }} />",
      "el.innerHTML = x",
      "el.outerHTML = x",
      'el.insertAdjacentHTML("beforeend", x)',
      "el.setHTMLUnsafe(x)",
      "range.createContextualFragment(x)",
      "document.write(x)",
      "eval(x)",
      "new Function(x)()",
      'Function("return 1")',
      'setTimeout("x()", 1)',
      'window.addEventListener("message", f)',
      "window.onmessage = f",
      "<body onMessage={f} />",
      "window.open(url)",
      "window?.open(url)",
      "globalThis.open(url)",
      'window["open"](url)',
      '<a href={url} target="_blank">',
      "<a target={'_blank'}>",
      'a.target = "_blank"',
      'open(url, "_BLANK")',
    ]) {
      expect(uses(code)).not.toEqual([]);
    }
    expect(uses('const medieval = 1; function evaluate() {}; toast(error.message); el.addEventListener("click", f)')).toEqual([]);
    expect(uses('AppInfo.openExternal(url); AppInfo.openWindow(path); setOpen(true); window.openDialog = 1')).toEqual([]);
  });
});

// R7: the TSX runtime, ccviewer/tsxvendor, makes code out of strings. It is for
// the pages of artifacts only: no source of the app's pages imports anything of
// it. tools/tsx-artifact/analyze.ts, which both use, only transforms text.
const vendorRuntime = join(frontend, "../tsxvendor");

// A string that names a path into it, as an import, a require or a URL would.
const namesVendorRuntime = (code: string) => /["'`](?:[^"'`\n]*\/)?tsxvendor(?:\/[^"'`\n]*)?["'`]/.test(code);

describe("R7 TSX runtime", () => {
  test("no source of the app's pages imports it", () => {
    const files = allSources();
    expect(existsSync(join(vendorRuntime, "runtime/main.ts"))).toBe(true);
    const found = files.filter(
      (file) => !relative(vendorRuntime, file).startsWith("..") || namesVendorRuntime(readFileSync(file, "utf8")),
    );
    expect(found.map((file) => relative(frontend, file))).toEqual([]);
  });

  test("the check can fail", () => {
    for (const code of [
      'import { runModules } from "../../../tsxvendor/runtime/loader.ts";',
      "export * from '../../../../ccviewer/tsxvendor/runtime/classes';",
      'await import("../../../tsxvendor/runtime/main")',
      'require("ccviewer/tsxvendor")',
      "new URL(`../../tsxvendor/${name}`, import.meta.url)",
    ]) {
      expect([code, namesVendorRuntime(code)]).toEqual([code, true]);
    }
    for (const code of [
      'import { walk } from "../../../../tools/tsx-artifact/analyze.ts";',
      "// the same as ccviewer/tsxvendor/build.ts",
      'const tsxModules = ["react"];',
    ]) {
      expect([code, namesVendorRuntime(code)]).toEqual([code, false]);
    }
  });
});

// R6: the policy lets frames load blob: and data: pages, for the downloads of
// an artifact. A blob: made by an app page would have the app's origin, so the
// app's pages make none and put nothing but artifact pages in a frame.

// The files that may render an <iframe>, relative to src. A frame added here is
// held to the rules of frameProblems.
const frameFiles = new Set(["app/artifacts/ArtifactFrame.tsx", "app/artifacts/Thumbnail.tsx", "app/artifacts/PreviewPane.tsx"]);

const anywhere: [string, RegExp][] = [
  ["createObjectURL", /\bcreateObjectURL\b/],
  // An object key is followed by a space.
  ["a blob: URL", /\bblob:(?!\s)/i],
  ["a data:text/html URL", /\bdata:text\/html/i],
  ["a frame made in code", /["'`](iframe|frame|embed)["'`]|\bcreateElement(NS)?\s*\([^)]*["'`]object["'`]/i],
];

// A frame's address may be set by its src attribute only.
const inFrameFiles: [string, RegExp][] = [
  ["an assignment to src or srcdoc", /\.\s*(src|srcdoc)\s*=(?!=)/i],
  ["setAttribute", /\bsetAttribute(NS)?\b/],
  ["the document of a frame", /\b(contentWindow|contentDocument)\b/],
];

interface Attribute {
  name: string;
  /** As written, with its quotes or braces; "" without a value. */
  value: string;
}

// The index after the string or the braces that open at i.
function skipValue(code: string, i: number): number {
  let depth = 0;
  let quote = "";
  for (; i < code.length; i++) {
    const char = code[i]!;
    if (quote) {
      if (char === "\\") i++;
      else if (char === quote) quote = "";
    } else if (char === '"' || char === "'" || char === "`") quote = char;
    else if (char === "{") depth++;
    else if (char === "}") depth--;
    if (!quote && depth === 0) return i + 1;
  }
  return i;
}

// The attributes of the tag whose name ends at i.
function attributes(code: string, i: number): Attribute[] {
  const found: Attribute[] = [];
  const gap = /(?:\s|\/\*[\s\S]*?\*\/|\/\/[^\n]*)*/y;
  const name = /[A-Za-z_][\w:.-]*/y;
  while (i < code.length) {
    gap.lastIndex = i;
    gap.exec(code);
    i = gap.lastIndex;
    if (code[i] === ">" || code.startsWith("/>", i)) return found;
    if (code[i] === "{") {
      const end = skipValue(code, i);
      found.push({ name: "{...}", value: code.slice(i, end) });
      i = end;
      continue;
    }
    name.lastIndex = i;
    const match = name.exec(code);
    if (!match) break;
    i = name.lastIndex;
    let value = "";
    const equals = /\s*=\s*/y;
    equals.lastIndex = i;
    if (equals.exec(code)) {
      const end = skipValue(code, equals.lastIndex);
      value = code.slice(equals.lastIndex, end);
      i = end;
    }
    found.push({ name: match[0].toLowerCase(), value });
  }
  found.push({ name: "{...}", value: "unread" }); // not understood: refused
  return found;
}

// Whether value is {artifactFrameURL(...)}, alone or with "!".
function isCheckedAddress(value: string): boolean {
  const start = /^\{\s*artifactFrameURL\(/.exec(value);
  if (!start) return false;
  let depth = 1;
  let i = start[0].length;
  for (; i < value.length && depth > 0; i++) {
    if (value[i] === "(") depth++;
    else if (value[i] === ")") depth--;
  }
  return depth === 0 && /^\s*!?\s*\}$/.test(value.slice(i));
}

const importsCheck = (code: string) =>
  /import\s*\{[^}]*\bartifactFrameURL\b[^}]*\}\s*from\s*["'][./]*(lib\/)?frames\.ts["']/.test(code) &&
  !/\bartifactFrameURL\s+as\b|\bas\s+artifactFrameURL\b|\b(function|const|let|var)\s+artifactFrameURL\b/.test(code);

function frameProblems(file: string, code: string): string[] {
  const problems = anywhere.filter(([, pattern]) => pattern.test(code)).map(([name]) => name);
  const allowed = frameFiles.has(file);
  if (allowed) problems.push(...inFrameFiles.filter(([, pattern]) => pattern.test(code)).map(([name]) => name));
  for (const match of code.matchAll(/<(iframe|frame|object|embed)(?=[\s/>])/g)) {
    const tag = match[1]!;
    if (!allowed || tag !== "iframe") {
      problems.push(`<${tag}>`);
      continue;
    }
    const found = attributes(code, match.index + match[0].length);
    const get = (name: string) => found.find((attribute) => attribute.name === name)?.value;
    if (get("{...}") !== undefined) problems.push("a frame with spread attributes");
    if (get("ref") !== undefined) problems.push("a frame with a ref");
    if (get("sandbox") === undefined) problems.push("a frame without sandbox");
    const src = get("src");
    if (src !== undefined && !(isCheckedAddress(src) && importsCheck(code))) {
      problems.push("a frame src that is not artifactFrameURL(...)");
    }
    if (get("srcdoc") !== undefined && (get("sandbox") !== '""' || src !== undefined)) {
      problems.push('a srcdoc frame without sandbox=""');
    }
  }
  return problems;
}

describe("R6 frames", () => {
  test("only artifact pages go into a frame, and no source makes a blob: or data: page", () => {
    const files = allSources();
    const names = files.map((file) => relative(sources, file));
    for (const file of frameFiles) expect(names).toContain(file);
    const found = files.flatMap((file) => {
      const name = relative(sources, file);
      return frameProblems(name, readFileSync(file, "utf8")).map((problem) => `${name}: ${problem}`);
    });
    expect(found).toEqual([]);
  });

  const listed = "app/artifacts/ArtifactFrame.tsx";
  const imported = 'import { artifactFrameURL } from "../../lib/frames.ts";\n';

  test("the check can fail", () => {
    for (const code of [
      "URL.createObjectURL(file)",
      "const make = URL.createObjectURL;",
      'location.href = "blob:" + id',
      "const a = `BLOB:${id}`",
      'const page = "data:text/html,<p>x</p>"',
      'document.createElement("iframe")',
      'const Tag = "iframe";',
      'createElement("embed", props)',
      'createElement("object", { data })',
      "<iframe src={url} />",
      '<iframe\n  sandbox="" srcDoc={html} />',
      "<frame src={url} />",
      "<object data={url} />",
      "<embed src={url} />",
    ]) {
      expect([code, frameProblems("app/Other.tsx", code)]).not.toEqual([code, []]);
    }
    for (const code of [
      '<iframe sandbox="" src={url} />',
      '<iframe sandbox="" src="https://example.com/" />',
      '<iframe sandbox="" src={artifactFrameURL(url) ?? url} />',
      '<iframe sandbox="" src={artifactFrameURL(url) || "about:blank"} />',
      '<iframe sandbox="" src={ready ? artifactFrameURL(url)! : url} />',
      "<iframe src={artifactFrameURL(url)!} />",
      '<iframe sandbox="" {...props} />',
      '<iframe sandbox="" src={artifactFrameURL(url)!} {...props} />',
      '<iframe sandbox="" ref={frame} />',
      "<iframe sandbox={S} onLoad={() => go()} src={url} />",
      "<iframe srcDoc={html} />",
      '<iframe sandbox="allow-same-origin" srcDoc={html} />',
      '<iframe sandbox="allow-scripts" srcdoc={html} />',
      '<iframe sandbox="" srcDoc={html} src={artifactFrameURL(url)!} />',
      '<object sandbox="" data={url} />',
      "frame.src = url",
      "frame.srcdoc = html",
      'frame.setAttribute("src", url)',
      "frame.contentWindow.location = url",
    ]) {
      expect([code, frameProblems(listed, imported + code)]).not.toEqual([code, []]);
    }
    const good = '<iframe sandbox="" src={artifactFrameURL(url)!} />';
    expect(frameProblems(listed, good)).not.toEqual([]); // not imported
    expect(frameProblems(listed, `const artifactFrameURL = (u) => u;\n${good}`)).not.toEqual([]);
    expect(frameProblems(listed, `import { artifactFrameURL } from "./mine.ts";\n${good}`)).not.toEqual([]);
  });

  test("the allowed forms pass", () => {
    for (const code of [
      '<iframe sandbox="" src={artifactFrameURL(url)!} />',
      "<iframe\n  key={id}\n  sandbox={SANDBOX}\n  onLoad={() => a > b}\n  src={artifactFrameURL(make(id))}\n/>",
      '<iframe sandbox="" srcDoc={html} />',
    ]) {
      expect([code, frameProblems(listed, imported + code)]).toEqual([code, []]);
    }
    expect(frameProblems("app/Other.tsx", 'type T = { blob: Blob }; const a = "data:image/png;base64,"; typeof x === "object"')).toEqual([]);
  });
});

// R4: the page of an HTML artifact on a card runs no script. Its sandbox is
// written out, so nothing computed can widen it.
describe("R4 thumbnails", () => {
  const sandboxes = (code: string) =>
    [...code.matchAll(/<iframe(?=[\s/>])/g)].map(
      (match) => attributes(code, match.index + match[0].length).find((a) => a.name === "sandbox")?.value,
    );
  const noScripts = (code: string) => {
    const found = sandboxes(code);
    return found.length > 0 && found.every((value) => value === '"allow-same-origin"');
  };

  test("the thumbnail frame has the sandbox of R4, and sends no referrer", () => {
    const code = readFileSync(join(sources, "app/artifacts/Thumbnail.tsx"), "utf8");
    expect(noScripts(code)).toBe(true);
    expect(code).toContain('referrerPolicy="no-referrer"');
  });

  test("the check can fail", () => {
    for (const code of [
      "<div />",
      "<iframe />",
      '<iframe sandbox="allow-scripts allow-same-origin" />',
      '<iframe sandbox="allow-same-origin allow-popups" />',
      "<iframe sandbox={SANDBOX} />",
      '<iframe sandbox="allow-same-origin" /><iframe sandbox="allow-scripts" />',
    ]) {
      expect([code, noScripts(code)]).toEqual([code, false]);
    }
  });
});

// R4: the HTML preview of the create page is a srcdoc frame with an empty
// sandbox: no script, an opaque origin, and no address to load.
describe("R4 create-page preview", () => {
  const previewProblems = (code: string): string[] => {
    const frames = [...code.matchAll(/<iframe(?=[\s/>])/g)];
    if (frames.length === 0) return ["no iframe"];
    return frames.flatMap((match) => {
      const found = attributes(code, match.index + match[0].length);
      const get = (name: string) => found.find((attribute) => attribute.name === name)?.value;
      const problems: string[] = [];
      if (get("{...}") !== undefined) problems.push("spread attributes");
      if (get("sandbox") !== '""') problems.push('sandbox is not the literal ""');
      if (get("srcdoc") === undefined) problems.push("no srcDoc");
      if (get("referrerpolicy") !== '"no-referrer"') problems.push("no referrerPolicy no-referrer");
      if (get("src") !== undefined) problems.push("a src");
      return problems;
    });
  };

  test("the preview frame is sandbox=\"\", srcDoc, no-referrer, with no src", () => {
    const code = readFileSync(join(sources, "app/artifacts/PreviewPane.tsx"), "utf8");
    expect(previewProblems(code)).toEqual([]);
  });

  test("the check can fail", () => {
    const good = '<iframe sandbox="" srcDoc={html} referrerPolicy="no-referrer" />';
    expect(previewProblems(good)).toEqual([]);
    expect(previewProblems('<iframe\n  title="Preview"\n  sandbox=""\n  referrerPolicy="no-referrer"\n  srcDoc={html}\n/>')).toEqual([]);
    for (const code of [
      "<div />",
      '<iframe sandbox="allow-scripts" srcDoc={html} referrerPolicy="no-referrer" />',
      '<iframe sandbox="allow-same-origin" srcDoc={html} referrerPolicy="no-referrer" />',
      "<iframe sandbox={SANDBOX} srcDoc={html} referrerPolicy=\"no-referrer\" />",
      '<iframe srcDoc={html} referrerPolicy="no-referrer" />',
      '<iframe sandbox="" referrerPolicy="no-referrer" />',
      '<iframe sandbox="" srcDoc={html} />',
      '<iframe sandbox="" srcDoc={html} referrerPolicy="origin" />',
      '<iframe sandbox="" srcDoc={html} referrerPolicy="no-referrer" src={url} />',
      '<iframe sandbox="" srcDoc={html} referrerPolicy="no-referrer" {...props} />',
      `${good}<iframe sandbox="allow-scripts" srcDoc={html} referrerPolicy="no-referrer" />`,
    ]) {
      expect([code, previewProblems(code)]).not.toEqual([code, []]);
    }
  });
});

describe("R6", () => {
  const page =readFileSync(join(frontend, "index.html"), "utf8");

  test("index.html carries exactly the policy", () => {
    const policies = [...page.matchAll(/<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]*)"/g)];
    expect(policies).toHaveLength(1);
    // Every platform's form of the artifact origins; the build changes nothing.
    const files = "artifact: http://*.artifact.localhost";
    expect(policies[0]![1]).toBe(
      [
        "default-src 'self'",
        "script-src 'self'",
        "style-src 'self' 'unsafe-inline'",
        `img-src 'self' data: ${files}`,
        // blob: and data: for the downloads an artifact frame starts (R6, R11).
        `frame-src ${files} blob: data:`,
        "connect-src 'self'",
        "object-src 'none'",
        "base-uri 'none'",
        "form-action 'none'",
      ].join("; "),
    );
  });

  test("the policy comes before anything it governs, and no script is inline", () => {
    const policy = page.indexOf("Content-Security-Policy");
    for (const tag of ["<script", "<link", "<style", "<img", "<iframe"]) {
      const at = page.indexOf(tag);
      if (at >= 0) expect(at).toBeGreaterThan(policy);
    }
    for (const [, attributes, body] of page.matchAll(/<script\b([^>]*)>([\s\S]*?)<\/script>/g)) {
      expect(attributes).toContain("src=");
      expect(body!.trim()).toBe("");
    }
    expect(page).not.toMatch(/\son[a-z]+\s*=/i);
  });
});
