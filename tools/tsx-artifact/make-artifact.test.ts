// Exit codes, what is printed and the title (spec 10 sections 2, 4.4, 5, 7, 8).

import { afterAll, describe, expect, test } from "bun:test";
import { existsSync, readFileSync } from "node:fs";
import { join } from "node:path";

import { help } from "./args";
import { formatSize } from "./report";
import { folder, put, readZip, removeFolders, run, tree } from "./testing";

afterAll(removeFolders);

const good = 'import { Camera } from "lucide-react"\nexport default function RampUpDashboard() { return <Camera /> }\n';
const bad = 'import dayjs from "dayjs"\nimport "./gone"\nexport default () => <p>{dayjs()}</p>\n';

describe("exit status", () => {
  test("help", async () => {
    expect(await run(folder(), ["--help"])).toEqual({ code: 0, stdout: help, stderr: "" });
  });

  test.each([[[]], [["a.tsx", "--nope"]], [["a.tsx", "--check", "--zip"]]])("2 for bad usage: %j", async (argv) => {
    const root = put(folder(), { "a.tsx": good });
    const result = await run(root, argv);
    expect(result.code).toBe(2);
    expect(result.stdout).toBe("");
    expect(result.stderr).toContain("--help");
    expect(Object.keys(tree(root))).toEqual(["a.tsx"]);
  });

  test("2 for a refused input", async () => {
    for (const argv of [["gone.tsx"], ["gone.tsx", "--check"]]) {
      const result = await run(folder(), argv);
      expect(result.code).toBe(2);
      expect(result.stderr).toContain("does not exist");
    }
  });

  test("0 for a build with problems, which are warnings; 1 for --check", async () => {
    const root = put(folder(), { "a.tsx": bad, "b.tsx": "export default (" });
    const build = await run(root, ["a.tsx"]);
    expect(build.code).toBe(0);
    expect(build.stderr).toContain('WARNING a.tsx: unsupported import "dayjs"\nhint: This package is not vendored.');
    expect(build.stderr).toContain('WARNING a.tsx: cannot find "./gone"\nhint: ');
    expect(readFileSync(join(root, "a-artifact/a.tsx"), "utf8")).toBe(bad);
    const syntax = await run(root, ["b.tsx"]);
    expect(syntax.code).toBe(0);
    expect(syntax.stderr).toContain("WARNING b.tsx: syntax error at line 1:");
    expect(existsSync(join(root, "b-artifact/index.html"))).toBe(true);
    for (const name of ["a.tsx", "b.tsx"]) expect((await run(root, [name, "--check"])).code).toBe(1);
  });
});

describe("--check", () => {
  test("says what is imported, and writes nothing", async () => {
    const root = put(folder(), { "app/index.tsx": good + 'import "./a"\n', "app/a.ts": "" });
    const result = await run(root, ["app", "--check"]);
    expect(result).toEqual({
      code: 0,
      stdout:
        "checked 2 file(s); bare imports: lucide-react, react/jsx-runtime\nok: every import is available\n",
      stderr: "",
    });
    expect(Object.keys(tree(root))).toEqual(["app", "app/a.ts", "app/index.tsx"]);
  });

  test("a line and a hint for each problem", async () => {
    const root = put(folder(), { "a.tsx": 'import fs from "node:fs"\nimport "../up"\nexport default fs' });
    const result = await run(root, ["a.tsx", "--check"]);
    expect(result.code).toBe(1);
    expect(result.stdout.split("\n")).toEqual([
      "checked 1 file(s); bare imports: node:fs",
      'FAIL a.tsx: unsupported import "node:fs"',
      "hint: Node built-in modules are not available in the browser.",
      'FAIL a.tsx: "../up" is outside the source folder',
      "hint: Move the file into the source folder.",
      "",
    ]);
  });

  test("nothing imported, and no vendor bundle needed", async () => {
    const root = put(folder(), { "a.ts": "export default 1" });
    const result = await run(root, ["a.ts", "--check"], folder());
    expect(result.stdout).toStartWith("checked 1 file(s); bare imports: none\n");
    expect(result.code).toBe(0);
  });

  test("a terminal gets no control characters from a source", async () => {
    const root = put(folder(), { "a.tsx": 'import "x\u001b[2J\u202e"' });
    const result = await run(root, ["a.tsx", "--check"]);
    expect(result.stdout).not.toMatch(/[\u001b\u202e]/);
    expect(result.stdout).toContain("x?[2J?");
  });
});

describe("hidden and sensitive files", () => {
  const source = {
    "app/index.tsx": good,
    "app/data.csv": "a,b",
    "app/.env": "A=invented",
    "app/.git/config": "invented",
    "app/node_modules/p/index.js": "invented",
    "app/server.key": "invented",
    "app/keys/serviceAccountKey.json": "invented",
  };
  const lines = [".env", ".git/", "keys/serviceAccountKey.json", "node_modules/", "server.key"].map(
    (path) => `skipped (hidden or sensitive): ${path}`,
  );
  const skippedLines = (stdout: string) => stdout.split("\n").filter((line) => line.startsWith("skipped"));

  test("are in neither the folder nor the zip, and each is named", async () => {
    const root = put(folder(), source);
    const result = await run(root, ["app", "--out", "out", "--zip"]);
    expect(result.code).toBe(0);
    expect(skippedLines(result.stdout)).toEqual(lines);
    // The hint stays last.
    expect(result.stdout).toEndWith("at /artifacts/new (or re-run with --zip)\n");
    const written = Object.keys(tree(join(root, "out"))).filter((path) => !path.startsWith("vendor"));
    expect(written).toEqual(["data.csv", "index.html", "index.tsx"]);
    const zipped = readZip(readFileSync(join(root, "out.zip"))).map((e) => e.name);
    expect(zipped.filter((name) => !name.startsWith("vendor/"))).toEqual(["index.html", "data.csv", "index.tsx"]);
  });

  test("--check names them too", async () => {
    const root = put(folder(), source);
    const result = await run(root, ["app", "--check"]);
    expect(result.code).toBe(0);
    expect(result.stdout.split("\n").slice(1)).toEqual(["ok: every import is available", ...lines, ""]);
  });

  test("a name from a file is printed without control characters", async () => {
    const root = put(folder(), { "app/index.tsx": good, "app/.a\u001b[2J": "x" });
    expect((await run(root, ["app", "--check"])).stdout).toContain("skipped (hidden or sensitive): .a?[2J\n");
  });

  test.each([
    ["a folder", { "app/index.tsx": 'import "./id_rsa"', "app/id_rsa.ts": "" }, "app", "id_rsa.ts"],
    ["a single file", { "a.tsx": 'import "./lib"', "lib/index.tsx": 'import "../.k"', ".k.js": "" }, "a.tsx", ".k.js"],
    ["the file itself", { "id_ed25519.tsx": good }, "id_ed25519.tsx", "id_ed25519.tsx"],
  ])("an import of one fails a build and a check: %s", async (_, files, input, named) => {
    const root = put(folder(), files);
    const before = tree(root);
    for (const argv of [[input, "--zip", "--out", "out"], [input, "--check"]]) {
      const result = await run(root, argv);
      expect(result.code).toBe(2);
      expect(result.stdout).toBe("");
      expect(result.stderr).toContain(named);
      expect(result.stderr).toContain("a hidden or sensitive file, which is never packaged");
    }
    expect(tree(root)).toEqual(before);
  });
});

describe("the report", () => {
  test("folder, title, files, vendor, total and the hint", async () => {
    const root = put(folder(), { "app/index.tsx": good, "app/data.csv": "x".repeat(2048) });
    const result = await run(root, ["app", "-o", "report"]);
    expect(result.code).toBe(0);
    const lines = result.stdout.split("\n");
    expect(lines.slice(0, 2)).toEqual([`Artifact folder: ${join(root, "report")}`, "Title: Ramp Up Dashboard"]);
    expect(lines.slice(2, 5).map((l) => l.trim().split(/\s+/)[0])).toEqual(["index.html", "data.csv", "index.tsx"]);
    expect(lines[3]).toEndWith("2.0 KB");
    expect(lines[5]).toMatch(/^Vendor: 4 files, .* \(vendor\/\)$/);
    expect(lines[6]).toMatch(/^Total: 7 files, /);
    expect(lines.slice(7)).toEqual(["", "Next: upload the folder report/ at /artifacts/new (or re-run with --zip)", ""]);
    expect(result.stdout).not.toContain("Zip:");
  });

  test("a zip line when one was made", async () => {
    const root = put(folder(), { "a.tsx": good });
    const result = await run(root, ["a.tsx", "--zip"]);
    expect(result.stdout).toContain(`Zip: ${join(root, "a-artifact.zip")} (`);
  });

  test("sizes", () => {
    expect([0, 1023, 1024, 1536, 1 << 20, 5 * (1 << 20)].map(formatSize)).toEqual([
      "0 B",
      "1023 B",
      "1.0 KB",
      "1.5 KB",
      "1.0 MB",
      "5.0 MB",
    ]);
  });
});

describe("the title", () => {
  async function titleOf(files: Record<string, string>, argv: string[]) {
    const root = put(folder(), files);
    const result = await run(root, [...argv, "--out", "out"]);
    expect(result.code).toBe(0);
    const printed = /^Title: (.*)$/m.exec(result.stdout)![1]!;
    expect(readFileSync(join(root, "out/index.html"), "utf8")).toContain(`<title>${printed}</title>`);
    return printed;
  }
  const named = "export default function RampUpDashboard() { return null }";

  test("--title first, then the comment, the component, the name, the fallback", async () => {
    const commented = `// @title From Comment\n${named}`;
    expect(await titleOf({ "a.tsx": commented }, ["a.tsx", "--title", " Asked   For "])).toBe("Asked For");
    expect(await titleOf({ "a.tsx": commented }, ["a.tsx"])).toBe("From Comment");
    expect(await titleOf({ "a.tsx": named }, ["a.tsx"])).toBe("Ramp Up Dashboard");
    expect(await titleOf({ "sales.tsx": "export default () => null" }, ["sales.tsx"])).toBe("sales");
    expect(await titleOf({ "q3 report/index.tsx": "export default function App() {}" }, ["q3 report"])).toBe("q3 report");
    expect(await titleOf({ "index.tsx": "export default () => null" }, ["index.tsx"])).toBe("TSX artifact");
  });
});
