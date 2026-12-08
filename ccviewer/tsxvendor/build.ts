// `make vendor`: bundles what a TSX artifact needs in the browser into
// ../internal/tsxvendor/dist, which the app embeds, with a manifest of the files
// and a hash of their content (docs/plan/02-architecture.md section 6). Nothing
// is fetched: everything comes from node_modules.

import { createHash } from "node:crypto";
import { mkdirSync, readdirSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { join } from "node:path";

import { isReactModule, vendorFile, VENDOR_MODULES } from "../../tools/tsx-artifact/analyze";

const here = import.meta.dir;
const out = join(here, "../internal/tsxvendor/dist");
const modules = join(here, "../../node_modules");

const reactNames = VENDOR_MODULES.filter(isReactModule);

// The files, and the bare imports each may keep: the browser resolves those
// with the import map, so that there is one copy of React.
const bundles: { file: string; entry: string; external: string[] }[] = [
  { file: "react.js", entry: "entries/react.ts", external: [] },
  ...VENDOR_MODULES.filter((name) => !isReactModule(name)).map((name) => ({
    file: vendorFile(name),
    entry: `entries/${name}.ts`,
    external: reactNames,
  })),
  { file: "tailwind.js", entry: "entries/tailwind.ts", external: [] },
  { file: "runtime.js", entry: "runtime/main.ts", external: reactNames },
];

async function bundle({ file, entry, external }: (typeof bundles)[number]): Promise<string> {
  const result = await Bun.build({
    entrypoints: [join(here, entry)],
    format: "esm",
    target: "browser",
    minify: true,
    metafile: true,
    external,
    define: { "process.env.NODE_ENV": '"production"' },
  });
  const text = await result.outputs[0]!.text();
  const fail = (why: string) => {
    throw new Error(`${file}: ${why}`);
  };
  for (const imported of new Bun.Transpiler().scanImports(text)) {
    if (!external.includes(imported.path)) fail(`imports "${imported.path}", which the page cannot resolve`);
  }
  // A require left in the output would fail in the browser.
  if (/\b__require\(/.test(text)) fail("has a require of a module that is not bundled");
  if (file !== "react.js") {
    const copy = Object.keys(result.metafile!.inputs).find((path) => /node_modules\/(react|react-dom|scheduler)\//.test(path));
    if (copy) fail(`has its own copy of ${copy}`);
  }
  return text;
}

// Every name of the four React packages must be an export of react.js.
function checkReactExports(text: string): void {
  const exported = new Set(new Bun.Transpiler().scan(text).exports);
  process.env.NODE_ENV = "production";
  for (const name of reactNames) {
    const missing = Object.keys(require(join(modules, name))).filter((key) => !exported.has(key));
    if (missing.length) throw new Error(`entries/react.ts does not export ${missing.join(", ")} of ${name}`);
  }
}

const sha256 = (data: Uint8Array) => createHash("sha256").update(data).digest("hex");

mkdirSync(out, { recursive: true });
// The README is committed, and keeps the directory there for go:embed.
for (const name of readdirSync(out)) {
  if (name !== "README.md") rmSync(join(out, name), { recursive: true, force: true });
}

const contents = new Map<string, Uint8Array>();
for (const item of bundles) {
  const text = await bundle(item);
  if (item.file === "react.js") checkReactExports(text);
  contents.set(item.file, new TextEncoder().encode(text));
}
contents.set("wrapper.html", readFileSync(join(here, "wrapper.html")));

const files = [...contents]
  .sort(([a], [b]) => (a < b ? -1 : 1))
  .map(([file, data]) => {
    writeFileSync(join(out, file), data);
    return { file, size: data.length, sha256: sha256(data) };
  });

// The same in internal/tsxvendor/manifest.go.
const hash = sha256(new TextEncoder().encode(files.map((f) => `${f.file}\n${f.sha256}\n`).join(""))).slice(0, 12);

const versions = Object.fromEntries(
  ["react", "react-dom", "lucide-react", "recharts", "sucrase", "tailwindcss"].map((name) => [
    name,
    (JSON.parse(readFileSync(join(modules, name, "package.json"), "utf8")) as { version: string }).version,
  ]),
);

// Last: without it the app refuses the bundle.
writeFileSync(join(out, "manifest.json"), `${JSON.stringify({ hash, modules: VENDOR_MODULES, versions, files }, null, 2)}\n`);

for (const { file, size } of files) console.log(`${file.padEnd(18)} ${(size / 1024).toFixed(1).padStart(8)} KiB`);
console.log(`vendor hash ${hash}`);
