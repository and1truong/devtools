import { afterAll, describe, expect, test } from "bun:test";
import { spawnSync } from "node:child_process";
import { chmodSync, mkdirSync, symlinkSync, truncateSync } from "node:fs";
import { join } from "node:path";

import { limits, readInput } from "./input";
import { folder, put, removeFolders } from "./testing";

afterAll(removeFolders);

const component = "export default () => null\n";

async function paths(cwd: string, path: string) {
  return [...(await readInput(cwd, path)).files.keys()].sort();
}

function fifo(path: string): void {
  expect(spawnSync("/usr/bin/mkfifo", [path]).status).toBe(0);
}

describe("a single file", () => {
  test("takes the file and what it imports, and no more", async () => {
    const root = put(folder(), {
      "dashboard.tsx": 'import a from "./lib/a"\nimport "./style.css"\nimport x from "dayjs"\nexport default [a, x]',
      "lib/a.ts": 'import b from "../b.js"\nexport default b',
      "b.js": "export default 1",
      "style.css": "p {}",
      "other.tsx": component,
    });
    const input = await readInput(root, "dashboard.tsx");
    expect([...input.files.keys()].sort()).toEqual(["b.js", "dashboard.tsx", "lib/a.ts"]);
    expect(input).toMatchObject({ mode: "file", root, name: "dashboard.tsx", entry: "dashboard.tsx" });
    expect(input.graph.problems.map((p) => p.specifier)).toEqual(["./style.css", "dayjs"]);
  });

  test("an import that leaves the folder is reported and not read", async () => {
    const root = put(folder(), {
      "app/index.tsx": 'import "../outside"\nimport "./sub/../../outside"',
      "outside.ts": "export const secret = 1",
    });
    const input = await readInput(root, "app/index.tsx");
    expect([...input.files.keys()]).toEqual(["index.tsx"]);
    expect(input.graph.problems.map((p) => p.kind)).toEqual(["outside", "outside"]);
  });

  test("a name no file can have is only unresolved", async () => {
    const root = put(folder(), { "a.tsx": `import "./${"x".repeat(400)}"\nimport "./a.tsx/b"` });
    const input = await readInput(root, "a.tsx");
    expect(input.graph.problems.map((p) => p.kind)).toEqual(["unresolved", "unresolved"]);
  });

  test.each(["a.js", "a.css", "a.TSX", "a"])("%s is not taken", async (name) => {
    const root = put(folder(), { [name]: component });
    await expect(readInput(root, name)).rejects.toThrow("is not a .tsx, .jsx or .ts file");
  });

  test.each(["a.jsx", "a.ts"])("%s is", async (name) => {
    const root = put(folder(), { [name]: "export default 1" });
    expect(await paths(root, name)).toEqual([name]);
  });

  test("5 MB at most", async () => {
    const root = put(folder(), { "a.tsx": "", "b.tsx": 'import "./big"', "big.ts": "" });
    truncateSync(join(root, "a.tsx"), limits.fileBytes + 1);
    truncateSync(join(root, "big.ts"), limits.fileBytes + 1);
    await expect(readInput(root, "a.tsx")).rejects.toThrow("is larger than");
    await expect(readInput(root, "b.tsx")).rejects.toThrow("is larger than");
    truncateSync(join(root, "a.tsx"), limits.fileBytes);
    expect(await paths(root, "a.tsx")).toEqual(["a.tsx"]);
  });

  test("all together and in number at most", async () => {
    const root = put(folder(), { "a.tsx": 'import "./b"', "b.ts": "export default 1" });
    await expect(readInput(root, "a.tsx", { ...limits, totalBytes: 20 })).rejects.toThrow("sources are larger");
    await expect(readInput(root, "a.tsx", { ...limits, files: 1 })).rejects.toThrow("more than 1 source files");
  });

  test("a link is refused: the input, an import and a folder on the way", async () => {
    const outside = put(folder(), { "secret.ts": "export default 1" });
    const root = put(folder(), { "a.tsx": 'import "./link"', "b.tsx": 'import "./dir/secret"', "real.tsx": component });
    symlinkSync(join(root, "real.tsx"), join(root, "input.tsx"));
    symlinkSync(join(outside, "secret.ts"), join(root, "link.ts"));
    symlinkSync(outside, join(root, "dir"));
    for (const name of ["input.tsx", "input.tsx/", "a.tsx", "b.tsx"]) {
      await expect(readInput(root, name)).rejects.toThrow("is a symlink");
    }
  });

  test("a special file is refused, without waiting for it", async () => {
    const root = put(folder(), { "a.tsx": 'import "./pipe"' });
    fifo(join(root, "pipe.tsx"));
    await expect(readInput(root, "pipe.tsx")).rejects.toThrow("is not a regular file");
    await expect(readInput(root, "a.tsx")).rejects.toThrow("is not a regular file");
  });

  test.each(["id_rsa.tsx", ".hidden.tsx"])("%s is refused, as the app refuses it", async (name) => {
    const root = put(folder(), { [name]: component });
    await expect(readInput(root, name)).rejects.toThrow("looks like a hidden or sensitive file");
  });

  test("what is not there", async () => {
    await expect(readInput(folder(), "gone.tsx")).rejects.toThrow("does not exist");
  });

  test("an import from a vendor folder is refused: the tool writes that one", async () => {
    const root = put(folder(), { "a.tsx": 'import "./vendor/x"', "vendor/x.ts": "" });
    await expect(readInput(root, "a.tsx")).rejects.toThrow("reserved");
  });
});

describe("a folder", () => {
  test("takes everything but dot names, node_modules and __MACOSX", async () => {
    const root = put(folder(), {
      "app/index.tsx": component,
      "app/data.csv": "a,b",
      "app/lib/unused.tsx": "(",
      "app/.env": "A=1",
      "app/.git/config": "x",
      "app/lib/.hidden": "x",
      "app/node_modules/pkg/index.js": "x",
      "app/lib/node_modules/pkg/index.js": "x",
      "app/__MACOSX/index.tsx": "x",
    });
    // A link that is left out by its name is not looked at.
    symlinkSync("/", join(root, "app/.link"));
    symlinkSync("/", join(root, "app/lib/.venv"));
    const input = await readInput(root, "app");
    expect([...input.files.keys()].sort()).toEqual(["data.csv", "index.tsx", "lib/unused.tsx"]);
    // Each is named, a folder as one; what macOS adds is not worth a word.
    expect(input.skipped).toEqual([
      ".env",
      ".git/",
      ".link",
      "lib/.hidden",
      "lib/.venv",
      "lib/node_modules/",
      "node_modules/",
    ]);
    expect(input).toMatchObject({ mode: "folder", root: join(root, "app"), name: "app", entry: "index.tsx" });
    // Only what the entry reaches is analyzed, as in the page.
    expect(input.graph.problems).toEqual([]);
  });

  test("leaves out the sensitive files of the app's import, without opening them", async () => {
    const left = [
      "AuthKey.P8",
      "cert.pem",
      "deploy/PROD.ENV",
      "deploy/secrets.yml",
      "infra/terraform.tfstate.backup",
      "keys/id_rsa",
      "keys/serviceAccountKey.json",
      "store.sqlite-wal",
      "store.sqlite3",
    ];
    // Near-misses, and folders of such a name, which the app takes too.
    const taken = ["env.ts", "index.tsx", "keys.txt", "my-secrets.yml", "old.env/readme.txt", "x.key/a.ts"];
    const root = put(folder(), {
      ...Object.fromEntries(taken.map((path) => [path, component])),
      ...Object.fromEntries(left.map((path) => [path, "invented"])),
      "Node_Modules/p/index.js": "x",
      ".DS_Store": "x",
    });
    for (const path of left) chmodSync(join(root, path), 0);
    // Neither read nor counted towards a limit.
    const input = await readInput(root, ".", { ...limits, files: taken.length });
    expect([...input.files.keys()].sort()).toEqual(taken);
    expect(input.skipped).toEqual(["Node_Modules/", ...left].sort());
  });

  test("a link or a special file of a sensitive name is refused, as any other", async () => {
    const linked = put(folder(), { "index.tsx": component });
    symlinkSync("index.tsx", join(linked, "a.pem"));
    await expect(readInput(linked, ".")).rejects.toThrow("is a symlink");
    const piped = put(folder(), { "index.tsx": component });
    fifo(join(piped, "a.key"));
    await expect(readInput(piped, ".")).rejects.toThrow("is not a regular file");
  });

  test.each<[string, string]>([
    ["./id_rsa", "id_rsa.ts"],
    ["./lib/ID_ED25519_work.js", "lib/ID_ED25519_work.js"],
    // The next candidate is not taken in its place.
    ["./id_dsa", "id_dsa.tsx"],
    ["./.secret", ".secret.ts"],
    ["./.cache/a", ".cache/a.ts"],
    ["./node_modules/p/index.js", "node_modules/p/index.js"],
  ])("an import of %s, which is left out, is refused", async (specifier, file) => {
    const files = { [file]: "export default 1", "id_dsa.ts": "export default 2" };
    const root = put(folder(), { "index.tsx": `import "${specifier}"\n${component}`, ...files });
    const message = `an import leads to "${file}", a hidden or sensitive file`;
    await expect(readInput(root, ".")).rejects.toThrow(message);
    await expect(readInput(root, "index.tsx")).rejects.toThrow(message);
  });

  test("an import of what is not there is only unresolved, whatever its name", async () => {
    const root = put(folder(), { "index.tsx": 'import "./.gone"\nimport "./id_rsa_gone"\nimport "./node_modules/p"' });
    for (const name of [".", "index.tsx"]) {
      const input = await readInput(root, name);
      expect(input.graph.problems.map((p) => p.kind)).toEqual(["unresolved", "unresolved", "unresolved"]);
    }
  });

  test.each(["index.jsx", "main.tsx", "lib/index.tsx"])("needs index.tsx, not %s", async (name) => {
    await expect(readInput(put(folder(), { [name]: component }), ".")).rejects.toThrow("has no index.tsx");
  });

  test.each(["index.html", "INDEX.html", "vendor/lib.js", "Vendor/lib.js", "vendor"])("refuses %s", async (name) => {
    const root = put(folder(), { "index.tsx": component, [name]: "x" });
    await expect(readInput(root, ".")).rejects.toThrow("reserved");
  });

  test("refuses an empty vendor folder too", async () => {
    const root = put(folder(), { "index.tsx": component });
    mkdirSync(join(root, "vendor"));
    await expect(readInput(root, ".")).rejects.toThrow("reserved");
  });

  test("refuses a link anywhere, and a linked folder as input", async () => {
    const outside = put(folder(), { "x.ts": "" });
    for (const [at, target] of [["lib/file.ts", join(outside, "x.ts")], ["dir", outside], ["dangling", "gone"]] as const) {
      const root = put(folder(), { "index.tsx": component, "lib/a.ts": "" });
      symlinkSync(target, join(root, at));
      await expect(readInput(root, ".")).rejects.toThrow("is a symlink");
    }
    const link = join(folder(), "app");
    symlinkSync(put(folder(), { "index.tsx": component }), link);
    await expect(readInput(".", link)).rejects.toThrow("is a symlink");
    await expect(readInput(".", `${link}/`)).rejects.toThrow("is a symlink");
  });

  test("refuses a special file", async () => {
    const root = put(folder(), { "index.tsx": component });
    fifo(join(root, "pipe"));
    await expect(readInput(root, ".")).rejects.toThrow("is not a regular file");
  });

  test("refuses unsafe names", async () => {
    for (const name of ["a\\b.ts", "a\nb.ts", "C:x"]) {
      await expect(readInput(put(folder(), { "index.tsx": component, [name]: "" }), ".")).rejects.toThrow("unsafe path");
    }
  });

  test("16 levels at most", async () => {
    const root = put(folder(), { "index.tsx": component, [`${"d/".repeat(15)}f`]: "x" });
    expect((await readInput(root, ".")).files.size).toBe(2);
    put(root, { [`${"e/".repeat(16)}f`]: "x" });
    await expect(readInput(root, ".")).rejects.toThrow("more than 16 segments");
  });

  test("the limits of the sources", async () => {
    expect(limits).toEqual({ fileBytes: 5 << 20, totalBytes: 50 << 20, files: 1984 });
    const root = put(folder(), { "index.tsx": component, "a": "12345678", "b": "x" });
    await expect(readInput(root, ".", { ...limits, files: 2 })).rejects.toThrow("more than 2 source files");
    await expect(readInput(root, ".", { ...limits, totalBytes: 30 })).rejects.toThrow("sources are larger");
    truncateSync(join(root, "a"), limits.fileBytes + 1);
    await expect(readInput(root, ".")).rejects.toThrow("is larger than");
  });
});
