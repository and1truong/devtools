import { afterAll, describe, expect, test } from "bun:test";
import { mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { buildWeb, DEAD_EVAL, withoutDeadEval } from "./build.ts";

const HOLDER = "node_modules/sucrase/dist/esm/transformers/RootTransformer.js";
const installed = join(import.meta.dir, "../..", HOLDER);

const roots: string[] = [];
afterAll(() => {
  for (const root of roots) rmSync(root, { recursive: true, force: true });
});

// A page of its own: files by path, the entry "main.js".
function page(files: Record<string, string>): { entry: string; outdir: string } {
  const root = mkdtempSync(join(tmpdir(), "ccv-web-"));
  roots.push(root);
  for (const [path, text] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), text);
  }
  return { entry: join(root, "main.js"), outdir: join(root, "dist") };
}

// What a build says when it fails, "" when it does not.
async function failure(files: Record<string, string>): Promise<string> {
  const { entry, outdir } = page(files);
  try {
    await buildWeb(entry, outdir);
    return "";
  } catch (error) {
    const { message, errors } = error as AggregateError;
    return [message, ...(errors ?? []).map(String)].join("\n");
  }
}

const importer = `import { code } from "./${HOLDER}"; console.log(code);`;

describe("the eval string of sucrase", () => {
  test("the installed sucrase holds it once, and nothing else of eval is left", () => {
    const left = withoutDeadEval(readFileSync(installed, "utf8"));
    expect(left).not.toMatch(/\beval\(/);
  });

  test("a file without it, or with it twice, is refused", () => {
    expect(() => withoutDeadEval("export const code = 1;")).toThrow("0 times, not once");
    expect(() => withoutDeadEval(`${DEAD_EVAL};${DEAD_EVAL};`)).toThrow("2 times, not once");
    expect(withoutDeadEval(`a(${DEAD_EVAL});`)).toBe('a("");');
  });

  test("the build empties it in the bundle and leaves the file on disk", async () => {
    const holder = `export const code = ${DEAD_EVAL};`;
    const { entry, outdir } = page({ "main.js": importer, [HOLDER]: holder });
    await buildWeb(entry, outdir);
    expect(readFileSync(join(outdir, "main.js"), "utf8")).not.toContain("eval(");
    expect(readFileSync(join(dirname(entry), HOLDER), "utf8")).toBe(holder);
  });

  test("the build fails when the string is not found", async () => {
    const changed = DEAD_EVAL.replace("eval(code)", "eval( code )");
    expect(await failure({ "main.js": importer, [HOLDER]: `export const code = ${changed};` })).toContain("0 times, not once");
  });

  test("the build fails when the file is not part of it", async () => {
    expect(await failure({ "main.js": "console.log(1);" })).toContain("was bundled 0 times, not once");
  });
});
