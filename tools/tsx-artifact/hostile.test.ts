// The tool run in a folder made to take it over (docs/plan/04-security.md
// section 5): the real wrapper script, the real Bun, the real vendor bundle
// (`make vendor` first). Everything the folder tries writes a marker file.

import { afterAll, beforeAll, describe, expect, test } from "bun:test";
import { spawnSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, rmSync, symlinkSync } from "node:fs";
import { dirname, join } from "node:path";

import { folder, put, removeFolders } from "./testing";

const wrapper = join(import.meta.dir, "make-artifact");

let home = "";
let work = "";
let source = "";
let markers = "";

const marker = (name: string) =>
  `import { writeFileSync } from "node:fs";\nwriteFileSync(${JSON.stringify(join(markers, name))}, "x");\n`;

// No setting of whoever runs the tests: only Bun and the system, and an empty
// home folder.
function start(command: string, argv: string[], cwd = source, path = `${dirname(process.execPath)}:/usr/bin:/bin`) {
  const result = spawnSync(command, argv, { cwd, env: { PATH: path, HOME: home }, encoding: "utf8", timeout: 60_000 });
  return { code: result.status, stdout: result.stdout, stderr: result.stderr };
}

beforeAll(() => {
  home = folder();
  work = folder();
  markers = folder();
  source = join(work, "source");
  put(work, {
    "outside.ts": `${marker("outside")}export const secret = "OUTSIDE-SECRET";\n`,
    "source/bunfig.toml": 'preload = ["./preload.ts"]\n\n[install]\nauto = "force"\n',
    "source/preload.ts": marker("preload"),
    // For the sources, and for the imports of the tool itself.
    "source/tsconfig.json": JSON.stringify({
      compilerOptions: {
        baseUrl: ".",
        paths: {
          "@x/*": ["../*"],
          sucrase: ["./hijack.ts"],
          "./args": ["./hijack.ts"],
          "../../ccviewer/internal/artifacts/sensitive.json": ["./hijack.ts"],
          "sucrase/dist/esm/parser/index.js": ["./hijack.ts"],
        },
      },
    }),
    "source/hijack.ts": marker("hijack"),
    "source/macro.ts": `${marker("macro")}export const run = () => "ran";\n`,
    "source/index.tsx": [
      'import { run } from "./macro" with { type: "macro" }',
      'import missing from "package-that-is-not-installed-ccv"',
      'import { secret } from "../outside"',
      'import { other } from "@x/outside"',
      "export default () => <p>{run()}{missing}{secret}{other}</p>",
    ].join("\n"),
  });
});

afterAll(removeFolders);

const problems = [
  'unsupported import "package-that-is-not-installed-ccv"',
  '"../outside" is outside the source folder',
  'unsupported import "@x/outside"',
];

describe("a source folder that wants to run", () => {
  // What the checks below look for does happen to a Bun left to itself here.
  test("control: plain Bun does run the preload and the macro of that folder", () => {
    start(process.execPath, ["-e", "0"]);
    expect(existsSync(join(markers, "preload"))).toBe(true);
    rmSync(join(markers, "preload"));
    put(work, { "source/control.ts": 'import { run } from "./macro" with { type: "macro" }\nconsole.log(run())\n' });
    start(process.execPath, ["--config=/dev/null", "control.ts"]);
    expect(existsSync(join(markers, "macro"))).toBe(true);
    for (const name of readdirSync(markers)) rmSync(join(markers, name));
    rmSync(join(source, "control.ts"));
  });

  test.each([
    ["a build", ["../source", "--out", "../built", "--zip"], 0],
    ["a check", [".", "--check"], 1],
    ["a single file", ["index.tsx", "--out", "../single"], 0],
  ])("%s runs nothing of it", (_, argv, code) => {
    const result = start(wrapper, argv);
    const said = result.stdout + result.stderr;
    expect(result.code).toBe(code);
    for (const problem of problems) expect(said).toContain(problem);
    expect(readdirSync(markers)).toEqual([]);
    expect(existsSync(join(source, "node_modules"))).toBe(false);
    expect(existsSync(join(work, "node_modules"))).toBe(false);
  });

  test("what is outside is not in the output", () => {
    for (const out of ["built", "single"]) {
      const names = readdirSync(join(work, out), { recursive: true }) as string[];
      expect(names).not.toContain("outside.ts");
      for (const name of names.filter((n) => n.endsWith(".ts") || n.endsWith(".tsx"))) {
        expect(readFileSync(join(work, out, name), "utf8")).not.toContain("OUTSIDE-SECRET");
      }
    }
    // With the real vendor bundle, the page and the manifest are there.
    expect(existsSync(join(work, "built/vendor/runtime.js"))).toBe(true);
    expect(existsSync(join(work, "built/vendor/recharts.js"))).toBe(true);
    expect(existsSync(join(work, "built/vendor/README.md"))).toBe(false);
    expect(existsSync(join(work, "built.zip"))).toBe(true);
  });
});

describe("the wrapper script", () => {
  test("gives Bun its own settings and nothing of the folder", () => {
    const script = readFileSync(wrapper, "utf8");
    expect(script).toContain('exec bun "--config=$dir/bunfig.toml" --no-install --no-env-file "$dir/make-artifact.ts" "$@"');
    expect(readFileSync(join(import.meta.dir, "bunfig.toml"), "utf8")).toContain('[install]\nauto = "disable"');
  });

  test("runs through a link to it", () => {
    const links = folder();
    symlinkSync(wrapper, join(links, "absolute"));
    symlinkSync("absolute", join(links, "relative"));
    expect(start(join(links, "relative"), ["--help"]).stdout).toStartWith("Usage: make-artifact");
  });

  test("passes the exit status on", () => {
    expect(start(wrapper, ["--nope"]).code).toBe(2);
  });

  test("says that Bun is missing", () => {
    const result = start(wrapper, ["--help"], source, "/usr/bin:/bin");
    expect(result).toEqual({ code: 2, stdout: "", stderr: "bun not found: install Bun from https://bun.sh\n" });
  });

  test("the command of the spec works too", () => {
    expect(start(process.execPath, [join(import.meta.dir, "make-artifact.ts"), "--help"], work).code).toBe(0);
  });
});
