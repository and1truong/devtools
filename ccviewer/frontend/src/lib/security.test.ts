// Static checks of the frontend (docs/plan/04-security.md R6 and R7). The pages
// are trusted: they call the bound Go methods, so no string may become markup
// or code in them, and nothing another frame posts to them may be heard.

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

describe("R7", () => {
  test("no source turns a string into markup or code, or listens for messages", () => {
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
    ]) {
      expect(uses(code)).not.toEqual([]);
    }
    expect(uses('const medieval = 1; function evaluate() {}; toast(error.message); el.addEventListener("click", f)')).toEqual([]);
  });
});

describe("R6", () => {
  const page = readFileSync(join(frontend, "index.html"), "utf8");

  test("index.html carries exactly the policy", () => {
    const policies = [...page.matchAll(/<meta\s+http-equiv="Content-Security-Policy"\s+content="([^"]*)"/g)];
    expect(policies).toHaveLength(1);
    // The build puts the base URL of the artifact files in its place.
    const files = "__CCV_FILES_BASE__";
    expect(policies[0]![1]).toBe(
      [
        "default-src 'self'",
        "script-src 'self'",
        "style-src 'self' 'unsafe-inline'",
        `img-src 'self' data: ${files}`,
        `frame-src ${files}`,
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
