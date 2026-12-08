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

describe("R6", () => {
  const page = readFileSync(join(frontend, "index.html"), "utf8");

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
