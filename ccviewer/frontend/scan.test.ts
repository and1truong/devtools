import { afterAll, describe, expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { patterns, scan } from "./scan.ts";

const roots: string[] = [];
afterAll(() => {
  for (const root of roots) rmSync(root, { recursive: true, force: true });
});

function dist(files: Record<string, string>): string {
  const root = mkdtempSync(join(tmpdir(), "ccv-scan-"));
  roots.push(root);
  for (const [path, text] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), text);
  }
  return root;
}

const names = (code: string) =>
  patterns()
    .filter(([, pattern]) => pattern.test(code))
    .map(([name]) => name);

// The script as "make web" runs it.
function run(dir: string): { status: number; error: string } {
  const { exitCode, stderr } = Bun.spawnSync([process.execPath, join(import.meta.dir, "scan.ts"), dir]);
  return { status: exitCode, error: stderr.toString() };
}

const refused: [string, string][] = [
  ["eval", "eval(x)"],
  ["eval", "a=eval (x)"],
  ["eval", "eval\n(x)"],
  ["eval", "window.eval(x)"],
  // A method of that name is refused too: it cannot be told from window.eval.
  ["eval", "model.eval(x)"],
  ["eval", "$eval(x)"],
  ["new Function", "new Function(x)()"],
  ["new Function", "new Function"],
  ["new Function", "new  Function (x)"],
  // What the minifier makes of "new Function(x)".
  ["new Function", "let a=Function(x)"],
  ["new Function", 'Function("return this")()'],
  ["new Function", "new window.Function(x)"],
  ["a timer given a string", 'setTimeout("x()",1)'],
  ["a timer given a string", "setTimeout('x()',1)"],
  ["a timer given a string", "setTimeout(`x(${a})`,1)"],
  ["a timer given a string", 'window.setInterval ( "x()", 1)'],
];

const allowed = [
  "isFunction(x)",
  "e.toFunction()",
  "function(a){return a}",
  'typeof f=="function"',
  "x instanceof Function",
  "Function.prototype.toString.call(f)",
  '"[object Function]"',
  "evaluate(x)",
  "retrieval(x)",
  "this.regenerateByEval(k,c)",
  "setTimeout(fn,10)",
  "setTimeout(()=>say(\"x\"),10)",
  "setInterval(tick,1e3)",
  "clearTimeout(id)",
];

describe("the scan of the built pages (R7)", () => {
  test.each(refused)("refuses %s in %p", (name, code) => {
    const found = scan(dist({ "main.js": `var a;${code};` }));
    expect(found).toHaveLength(1);
    expect(found[0]).toStartWith(`main.js: ${name}, at `);
  });

  test.each(allowed)("passes %p", (code) => {
    expect(names(code)).toEqual([]);
  });

  test("passes a script of all the look-alikes", () => {
    expect(scan(dist({ "main.js": allowed.join(";\n") }))).toEqual([]);
  });

  test("reads every script, also below the directory", () => {
    const dir = dist({ "main.js": "var a", "chunks/b.mjs": "eval(x)", "page.css": "eval(x)" });
    expect(scan(dir).map((line) => line.split(",")[0])).toEqual(["chunks/b.mjs: eval"]);
  });

  test("the command fails on a find and on nothing to search, and passes otherwise", () => {
    expect(run(dist({ "main.js": "setTimeout(fn,10)" }))).toEqual({ status: 0, error: "" });
    const found = run(dist({ "main.js": "let a=Function(x)" }));
    expect(found.status).toBe(1);
    expect(found.error).toContain("main.js: new Function");
    expect(run(dist({ "page.css": "a{}" })).status).not.toBe(0);
    expect(run(join(dist({}), "missing")).status).not.toBe(0);
  });

  test("a source scan whose patterns cannot be read is an error", () => {
    const source = readFileSync(join(import.meta.dir, "src/lib/security.test.ts"), "utf8");
    expect(() => patterns("")).toThrow('no "forbidden" list');
    expect(() => patterns(source.replace('["eval",', '["evil",'))).toThrow('"eval" 0 times, not once');
    expect(() => patterns(source.replace(/^.*\["a timer given a string".*$/m, "$&\n$&"))).toThrow("2 times, not once");
  });

  test("make web ends with it, and mygo build runs make web", () => {
    const makefile = readFileSync(join(import.meta.dir, "../../Makefile"), "utf8");
    const web = /^web:\n((?:\t.*\n)+)/m.exec(makefile)?.[1];
    expect(web?.trimEnd().split("\n").at(-1)).toBe("\tbun ccviewer/frontend/scan.ts ccviewer/frontend/dist");
    const config = JSON.parse(readFileSync(join(import.meta.dir, "../mygo.json"), "utf8"));
    expect(JSON.stringify(config)).toContain('"buildCommand":"make -C .. web"');
  });
});
