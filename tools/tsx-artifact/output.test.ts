// Write safety (spec 10 section 4.1): the tool replaces and removes only what it
// wrote itself.

import { afterAll, describe, expect, test } from "bun:test";
import { chmodSync, linkSync, mkdirSync, readFileSync, rmSync, symlinkSync, unlinkSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import { readInput } from "./input";
import { artifactFiles, markerPath, readVendor, wrapperPage, writeOutput } from "./output";
import { fakeVendor, folder, put, readZip, removeFolders, run, tree } from "./testing";

afterAll(removeFolders);

const component = "export default function Sales() { return null }\n";

// A workspace with a source folder "app".
function workspace(files: Record<string, string> = {}) {
  return put(folder(), { "app/index.tsx": component, "app/lib/a.ts": "export default 1\n", ...files });
}

async function built(root: string, ...more: string[]) {
  const result = await run(root, ["app", "--out", "out", ...more]);
  expect(result.stderr).toBe("");
  expect(result.code).toBe(0);
  return result;
}

// Runs the tool, which must refuse and leave everything as it was.
async function refused(root: string, argv: string[], message: string) {
  const before = tree(root);
  const result = await run(root, argv);
  expect(result.stderr).toContain(message);
  expect(result.code).toBe(2);
  expect(result.stdout).toBe("");
  expect(tree(root)).toEqual(before);
}

describe("what is written", () => {
  test("the page, the sources, the vendor bundle and the list of it all", async () => {
    const root = workspace({ "app/pic.svg": "<svg/>" });
    await built(root);
    const out = tree(join(root, "out"));
    expect(Object.keys(out).sort()).toEqual([
      "index.html",
      "index.tsx",
      "lib",
      "lib/a.ts",
      "pic.svg",
      "vendor",
      "vendor/manifest.json",
      "vendor/react.js",
      "vendor/runtime.js",
      "vendor/tsx-artifact.json",
      "vendor/wrapper.html",
    ]);
    expect(out["index.tsx"]).toBe(component);
    expect(out["index.html"]).toContain("<title>Sales</title>");
    expect(out["index.html"]).toContain('<meta name="artifact-entry" content="./index.tsx">');
    expect(out["index.html"]).toContain('<meta name="artifact-tailwind" content="on">');
    expect(out["index.html"]).toContain('src="./vendor/runtime.js"');
    // Nothing is left next to it.
    expect(Object.keys(tree(root)).filter((p) => !p.includes("/"))).toEqual(["app", "out"]);
    expect(Object.keys((JSON.parse(out[markerPath]!) as { files: object }).files)).toContain("index.html");
  });

  test("a single file keeps its name; the zip holds what the folder does but the list", async () => {
    const root = put(folder(), { "dash board.tsx": component });
    const result = await run(root, ["dash board.tsx", "--zip", "--no-tailwind"]);
    expect(result.code).toBe(0);
    const out = join(root, "dash board-artifact");
    const page = readFileSync(join(out, "index.html"), "utf8");
    expect(page).toContain('content="./dash%20board.tsx"');
    expect(page).toContain('<meta name="artifact-tailwind" content="off">');
    const zip = readZip(readFileSync(`${out}.zip`));
    expect(zip.map((e) => e.name)).toEqual([
      "index.html",
      "dash board.tsx",
      "vendor/manifest.json",
      "vendor/react.js",
      "vendor/runtime.js",
      "vendor/wrapper.html",
    ]);
    for (const e of zip) expect(e.data.equals(readFileSync(join(out, e.name)))).toBe(true);
  });

  test("the values of the page are escaped, in one pass", () => {
    const page = wrapperPage(
      '<title>__ART_TITLE__</title><meta content="__ART_ENTRY__"><i>__ART_TAILWIND__</i>',
      `</title><script>"'& __ART_ENTRY__ $& __ART_TAILWIND__`,
      'a b/c#d?"<.tsx',
      true,
    );
    expect(page).toBe(
      "<title>&lt;/title&gt;&lt;script&gt;&#34;&#39;&amp; __ART_ENTRY__ $&amp; __ART_TAILWIND__</title>" +
        '<meta content="./a%20b/c%23d%3F%22%3C.tsx"><i>on</i>',
    );
  });
});

describe("replacing an earlier output", () => {
  test("a rebuild replaces folder and zip, and drops what is gone from the source", async () => {
    const root = workspace();
    await built(root, "--zip");
    rmSync(join(root, "app/lib/a.ts"));
    put(root, { "app/new.ts": "n" });
    await built(root, "--zip");
    const out = tree(join(root, "out"));
    expect(out["new.ts"]).toBe("n");
    expect(Object.keys(out)).not.toContain("lib/a.ts");
    expect(Object.keys(out)).not.toContain("lib");
    expect(readZip(readFileSync(join(root, "out.zip"))).map((e) => e.name)).toContain("new.ts");
    expect(Object.keys(tree(root)).filter((p) => !p.includes("/"))).toEqual(["app", "out", "out.zip"]);
  });

  test("also one of which files were deleted, leaving nothing behind", async () => {
    const root = workspace({ "app/gone/b.ts": "" });
    await built(root);
    rmSync(join(root, "out/index.html"));
    rmSync(join(root, "out/lib"), { recursive: true });
    // An emptied folder of the list stays one of the tool's.
    rmSync(join(root, "out/gone/b.ts"));
    rmSync(join(root, "app/gone"), { recursive: true });
    await built(root);
    expect(tree(join(root, "out"))["lib/a.ts"]).toBe("export default 1\n");
    expect(Object.keys(tree(root)).filter((p) => !p.includes("/"))).toEqual(["app", "out"]);
  });

  test("an empty folder is written into; missing folders are made", async () => {
    const root = workspace();
    mkdirSync(join(root, "out"));
    await built(root);
    expect((await run(root, ["app", "--out", "deep/er/out"])).code).toBe(0);
    expect(tree(root)["deep/er/out/index.tsx"]).toBe(component);
  });
});

describe("the files of Finder", () => {
  // Not text, as the real ones are not: the bytes must come through as they are.
  const bytes = (n: number) => Buffer.from([0, 1, 0xff, 0xfe, n]);
  const finder = [".DS_Store", "lib/.DS_Store", "lib/deep/.DS_Store", "vendor/.DS_Store"];
  const source = { "app/lib/deep/b.ts": "export default 2\n" };
  const topLevel = (root: string) => Object.keys(tree(root)).filter((p) => !p.includes("/"));

  async function visited() {
    const root = workspace(source);
    await built(root, "--zip");
    finder.forEach((path, i) => writeFileSync(join(root, "out", path), bytes(i)));
    return root;
  }
  const expectKept = (root: string) =>
    finder.forEach((path, i) => expect(readFileSync(join(root, "out", path))).toEqual(bytes(i)));

  test("do not stop a rebuild, move along at any depth and are not zipped", async () => {
    const root = await visited();
    put(root, { "app/new.ts": "n" });
    // Twice: what was carried over is still not one of the tool's files.
    for (let i = 0; i < 2; i++) {
      await built(root, "--zip");
      expectKept(root);
    }
    expect(tree(join(root, "out"))["new.ts"]).toBe("n");
    const listed = JSON.parse(readFileSync(join(root, "out", markerPath), "utf8")) as { files: object };
    expect(Object.keys(listed.files).filter((p) => p.includes(".DS_Store"))).toEqual([]);
    const zipped = readZip(readFileSync(join(root, "out.zip"))).map((e) => e.name);
    expect(zipped.filter((p) => p.includes(".DS_Store"))).toEqual([]);
    // Nothing of the previous output is left behind.
    expect(topLevel(root)).toEqual(["app", "out", "out.zip"]);
  });

  test("one whose folder the new output does not have stops it, with nothing touched", async () => {
    const root = await visited();
    rmSync(join(root, "app/lib/deep"), { recursive: true });
    await refused(root, ["app", "--out", "out", "--zip"], 'no folder for "lib/deep/.DS_Store"');
    expectKept(root);
    // Deleting it, as said, is enough.
    unlinkSync(join(root, "out/lib/deep/.DS_Store"));
    await built(root);
    expect(Object.keys(tree(join(root, "out")))).not.toContain("lib/deep");
    expect(readFileSync(join(root, "out/lib/.DS_Store"))).toEqual(bytes(1));
  });

  test("also when a file takes the place of that folder", async () => {
    const root = await visited();
    rmSync(join(root, "app/lib"), { recursive: true });
    put(root, { "app/lib": "now a file" });
    await refused(root, ["app", "--out", "out"], "no folder for");
  });

  test("one that appears while the new output is written moves along too", async () => {
    const root = workspace();
    await built(root);
    const input = await readInput(root, "app");
    const files = artifactFiles(input, readVendor(fakeVendor()), "New", true);
    const out = join(root, "out");
    const written = writeOutput({ input, files, out, zip: false, beforeReplace: () => put(out, { "lib/.DS_Store": "late" }) });
    expect(written.warnings).toEqual([]);
    expect(tree(out)["lib/.DS_Store"]).toBe("late");
    expect(topLevel(root)).toEqual(["app", "out"]);
  });

  test("a folder that holds nothing else is not an earlier output", async () => {
    const root = workspace({ "out/lib/.DS_Store": "x" });
    await refused(root, ["app", "--out", "out"], "is not an output of this tool");
  });
});

describe("refused, with nothing touched", () => {
  test.each(["a file", "a link to an empty folder", "a link to an earlier output"])("the output is %s", async (what) => {
    const root = workspace();
    if (what === "a file") put(root, { out: "mine" });
    else {
      if (what === "a link to an earlier output") await run(root, ["app", "--out", "real"]);
      else mkdirSync(join(root, "real"));
      symlinkSync("real", join(root, "out"));
    }
    const message = what === "a file" ? "is not a folder" : "is a symlink";
    await refused(root, ["app", "--out", "out"], message);
    await refused(root, ["app", "--out", "out/"], message === "is not a folder" ? message : "is a symlink");
  });

  test.each<[string, Record<string, string>]>([
    ["files of the user", { "out/notes.txt": "mine" }],
    ["only a Finder file", { "out/.DS_Store": "x" }],
    // Looking like an output is not enough: the list says what is one.
    ["a page and a vendor bundle", { "out/index.html": "<meta name=\"artifact-entry\">", "out/vendor/manifest.json": "{}" }],
    ["a list of another tool", { "out/vendor/tsx-artifact.json": '{"tool":"other","files":{}}' }],
    ["a list that is not one", { "out/vendor/tsx-artifact.json": "[" }],
    ["a list that leads out", { "out/vendor/tsx-artifact.json": '{"tool":"tsx-artifact","files":{"../app/index.tsx":"0"}}' }],
  ])("a folder with %s", async (_, files) => {
    await refused(workspace(files), ["app", "--out", "out"], "is not an output of this tool");
  });

  test.each<[string, (out: string) => void, string]>([
    ["a file added", (out) => put(out, { "notes.txt": "mine" }), 'did not write "notes.txt"'],
    ["a file added deeper", (out) => put(out, { "lib/mine.ts": "m" }), 'did not write "lib/mine.ts"'],
    ["a file added to vendor", (out) => put(out, { "vendor/mine.js": "m" }), 'did not write "vendor/mine.js"'],
    ["a folder named as a Finder file", (out) => mkdirSync(join(out, ".DS_Store")), 'did not write ".DS_Store"'],
    ["a link named as a Finder file", (out) => symlinkSync("index.tsx", join(out, "lib/.DS_Store")), 'did not write "lib/.DS_Store"'],
    ["a dangling link of that name", (out) => symlinkSync("gone", join(out, ".DS_Store")), 'did not write ".DS_Store"'],
    ["a name that only looks like Finder's", (out) => put(out, { ".ds_store": "x" }), 'did not write ".ds_store"'],
    ["another Finder-like file", (out) => put(out, { "._index.tsx": "x" }), 'did not write "._index.tsx"'],
    ["a folder of the user with a Finder file", (out) => put(out, { "mine/.DS_Store": "x" }), 'did not write "mine"'],
    [
      "a Finder file next to a file added",
      (out) => put(out, { ".DS_Store": "x", "notes.txt": "mine" }),
      'did not write "notes.txt"',
    ],
    ["an empty folder added", (out) => mkdirSync(join(out, "mine")), 'did not write "mine"'],
    ["a file changed", (out) => writeFileSync(join(out, "index.tsx"), "edited"), '"index.tsx" in it was changed'],
    [
      "a file turned into a link",
      (out) => {
        unlinkSync(join(out, "index.tsx"));
        symlinkSync("../app/index.tsx", join(out, "index.tsx"));
      },
      'did not write "index.tsx"',
    ],
    [
      "a folder turned into a link",
      (out) => {
        rmSync(join(out, "lib"), { recursive: true });
        symlinkSync("../app/lib", join(out, "lib"));
      },
      'did not write "lib"',
    ],
  ])("an earlier output with %s", async (_, change, message) => {
    const root = workspace();
    await built(root);
    change(join(root, "out"));
    await refused(root, ["app", "--out", "out"], message);
  });

  test("an output inside the source", async () => {
    const root = workspace();
    await refused(root, ["app", "--out", "app/out"], "is inside the source folder");
    await refused(root, ["app", "--out", "app/lib/deep/out"], "is inside the source folder");
    await refused(root, ["app", "--out", "app"], "is inside the source folder");
    // The default output, run from within the source.
    const before = tree(root);
    const inside = await run(join(root, "app"), ["."]);
    expect(inside.code).toBe(2);
    expect(inside.stderr).toContain("is inside the source folder");
    expect(tree(root)).toEqual(before);
  });

  test("also when another name leads there", async () => {
    const root = workspace();
    symlinkSync("app/lib", join(root, "alias"));
    await refused(root, ["app", "--out", "alias/out"], "is inside the source folder");
    // The file system of a Mac does not tell these apart.
    if (process.platform === "darwin") await refused(root, ["app", "--out", "APP/out"], "is inside the source folder");
  });

  test("an output that contains the source", async () => {
    const root = put(folder(), { "work/app/index.tsx": component });
    await refused(root, ["work/app", "--out", "work"], "contains the source");
    await refused(root, ["work/app", "--out", "."], "contains the source");
    await refused(root, ["work/app/index.tsx", "--out", "work/app"], "contains the source");
    await refused(root, ["work/app/index.tsx", "--out", "work"], "contains the source");
    // A single file: also what it imports.
    put(root, { "work/app/one.tsx": 'import "./parts/p"', "work/app/parts/p.ts": "" });
    await refused(root, ["work/app/one.tsx", "--out", "work/app/parts"], "contains the source");
  });

  test("a single file may have its output next to it", async () => {
    const root = put(folder(), { "one.tsx": component });
    expect((await run(root, ["one.tsx"])).code).toBe(0);
    expect((await run(root, ["one.tsx"])).code).toBe(0);
  });

  test.each<[string, (root: string) => void, string]>([
    ["a folder", (root) => mkdirSync(join(root, "out.zip")), "is not a regular file"],
    ["a link", (root) => symlinkSync("app/index.tsx", join(root, "out.zip")), "is not a regular file"],
    ["a dangling link", (root) => symlinkSync("elsewhere", join(root, "out.zip")), "is not a regular file"],
    ["a file of the user", (root) => put(root, { "out.zip": "mine" }), "is not a zip of this tool"],
    ["a source file", (root) => linkSync(join(root, "app/index.tsx"), join(root, "out.zip")), "overwrite a source file"],
  ])("a zip target that is %s", async (_, make, message) => {
    const root = workspace();
    make(root);
    await refused(root, ["app", "--out", "out", "--zip"], message);
    // Without --zip it is none of the tool's business.
    await built(root);
  });

  test("a zip that was changed since", async () => {
    const root = workspace();
    await built(root, "--zip");
    const zip = readFileSync(join(root, "out.zip"));
    zip[40]! ^= 1;
    writeFileSync(join(root, "out.zip"), zip);
    const before = readFileSync(join(root, "out/index.html"), "utf8");
    const result = await run(root, ["app", "--out", "out", "--zip", "--title", "Other"]);
    expect(result.code).toBe(2);
    expect(readFileSync(join(root, "out.zip")).equals(zip)).toBe(true);
    expect(readFileSync(join(root, "out/index.html"), "utf8")).toBe(before);
  });
});

describe("complete or unchanged", () => {
  async function prepared() {
    const root = workspace();
    await built(root, "--zip");
    put(root, { "app/new.ts": "n" });
    const input = await readInput(root, "app");
    const files = artifactFiles(input, readVendor(fakeVendor()), "New", true);
    return { root, input, files, out: join(root, "out"), zip: true };
  }
  const withoutSource = (root: string) =>
    Object.fromEntries(Object.entries(tree(root)).filter(([path]) => !path.startsWith("app")));

  test("a failure before the replacement leaves the old output and no staging", async () => {
    const options = await prepared();
    const before = withoutSource(options.root);
    expect(() =>
      writeOutput({
        ...options,
        beforeReplace: () => {
          throw new Error("disk full");
        },
      }),
    ).toThrow("disk full");
    expect(withoutSource(options.root)).toEqual(before);
  });

  test("what appears in the output while it is written is kept", async () => {
    const options = await prepared();
    expect(() => writeOutput({ ...options, beforeReplace: () => put(options.out, { "late.txt": "mine" }) })).toThrow(
      'did not write "late.txt"',
    );
    expect(tree(options.out)["late.txt"]).toBe("mine");
    expect(tree(options.out)["new.ts"]).toBeUndefined();
    expect(Object.keys(tree(options.root)).filter((p) => !p.includes("/"))).toEqual(["app", "out", "out.zip"]);
  });

  test("so is a zip put there meanwhile", async () => {
    const options = await prepared();
    expect(() => writeOutput({ ...options, beforeReplace: () => writeFileSync(`${options.out}.zip`, "mine") })).toThrow(
      "is not a zip of this tool",
    );
    expect(readFileSync(`${options.out}.zip`, "utf8")).toBe("mine");
    expect(tree(options.out)["new.ts"]).toBeUndefined();
  });

  test.skipIf(process.getuid?.() === 0)("a folder that cannot be written", async () => {
    const root = workspace();
    mkdirSync(join(root, "locked"));
    chmodSync(join(root, "locked"), 0o500);
    try {
      await refused(root, ["app", "--out", "locked/out"], "EACCES");
    } finally {
      chmodSync(join(root, "locked"), 0o700);
    }
  });
});

describe("the vendor bundle", () => {
  test("not built", () => {
    expect(() => readVendor(folder())).toThrow('run "make vendor" first');
  });

  test("not as its manifest says", () => {
    const vendor = fakeVendor();
    writeFileSync(join(vendor, "react.js"), "changed");
    expect(() => readVendor(vendor)).toThrow("is damaged");
    rmSync(join(vendor, "react.js"));
    expect(() => readVendor(vendor)).toThrow("is damaged");
  });

  test("a build without one writes nothing", async () => {
    const root = workspace();
    const result = await run(root, ["app", "--out", "out"], folder());
    expect(result.code).toBe(2);
    expect(Object.keys(tree(root)).filter((p) => !p.includes("/"))).toEqual(["app"]);
  });
});
