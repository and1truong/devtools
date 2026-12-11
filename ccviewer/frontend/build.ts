// Bundles the app's pages into ccviewer/frontend/dist (make web).
//
// The create form checks the imports of a component with the analyzer the viewer
// uses (tools/tsx-artifact/analyze.ts), which brings sucrase into the bundle.
// One file of sucrase holds, in a string, a method that calls eval: the code that
// its react-hot-loader transform writes into classes. The analyzer never turns
// that transform on, but "make web" refuses any bundle with that text in it
// (docs/plan/04-security.md R7). So the string is emptied here, as the file is
// bundled; node_modules stays as it is. Anything but exactly that string in
// exactly that file fails the build: a changed sucrase has to be looked at again.

import { join } from "node:path";
import type { BunPlugin } from "bun";

export const DEAD_EVAL = '"__reactstandin__regenerateByEval(key, code) {this[key] = eval(code);}"';

const HOLDER = /[\\/]node_modules[\\/]sucrase[\\/]dist[\\/]esm[\\/]transformers[\\/]RootTransformer\.js$/;

export function withoutDeadEval(source: string): string {
  const parts = source.split(DEAD_EVAL);
  if (parts.length !== 2) {
    throw new Error(`sucrase's RootTransformer.js holds the react-hot-loader eval string ${parts.length - 1} times, not once`);
  }
  return parts.join('""');
}

// plugins: more plugins for a build of the same pages by another app
// (ccweb/frontend/build.ts); ccviewer's own build gives none.
export async function buildWeb(entry: string, outdir: string, plugins: BunPlugin[] = []): Promise<void> {
  let emptied = 0;
  const plugin: BunPlugin = {
    name: "sucrase-dead-eval",
    setup(build) {
      build.onLoad({ filter: HOLDER }, async ({ path }) => {
        const contents = withoutDeadEval(await Bun.file(path).text());
        emptied++;
        return { contents, loader: "js" };
      });
    },
  };
  // As "bun build --target browser --production" does it.
  await Bun.build({
    entrypoints: [entry],
    outdir,
    target: "browser",
    minify: true,
    define: { "process.env.NODE_ENV": '"production"' },
    jsx: { runtime: "automatic", development: false },
    plugins: [plugin, ...plugins],
  });
  if (emptied !== 1) {
    throw new Error(`sucrase's RootTransformer.js was bundled ${emptied} times, not once: see ccviewer/frontend/build.ts`);
  }
}

if (import.meta.main) {
  await buildWeb(join(import.meta.dir, "src", "main.tsx"), join(import.meta.dir, "dist"));
}
