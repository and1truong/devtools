// Bundles ccviewer's frontend, unchanged, for ccweb into ccweb/frontend/dist
// (make ccweb-web; docs/ccweb/01-architecture.md section 10).
//
// ccviewer's build (buildWeb) does the bundling. This file adds one plugin with
// the two things that differ in a browser, and fails unless both applied:
//   - the module "mygo-runtime" is src/runtime.ts (the web runtime), so no MyGo
//     runtime is in the bundle;
//   - an import of ccviewer's src/lib/frames.ts from a file under
//     ccviewer/frontend/src is src/frames.ts (artifact origins of ccweb).

import { dirname, join, resolve, sep } from "node:path";
import type { BunPlugin } from "bun";
import { buildWeb } from "../../ccviewer/frontend/build.ts";

const HERE = import.meta.dir;
const VIEWER_SRC = join(HERE, "../../ccviewer/frontend/src");
const VIEWER_FRAMES = join(VIEWER_SRC, "lib/frames.ts");

export const RUNTIME = join(HERE, "src/runtime.ts");
export const FRAMES = join(HERE, "src/frames.ts");
export const ENTRY = join(VIEWER_SRC, "main.tsx");

export interface Hits {
  runtime: number;
  frames: number;
}

export function overrides(): { plugin: BunPlugin; hits: Hits } {
  const hits: Hits = { runtime: 0, frames: 0 };
  const plugin: BunPlugin = {
    name: "ccweb-overrides",
    setup(build) {
      build.onResolve({ filter: /^mygo-runtime$/ }, () => {
        hits.runtime++;
        return { path: RUNTIME };
      });
      build.onResolve({ filter: /(^|\/)frames(\.ts)?$/ }, ({ path, importer }) => {
        if (!path.startsWith(".") || !importer.startsWith(VIEWER_SRC + sep)) return undefined;
        const target = resolve(dirname(importer), path);
        if (target !== VIEWER_FRAMES && `${target}.ts` !== VIEWER_FRAMES) return undefined;
        hits.frames++;
        return { path: FRAMES };
      });
    },
  };
  return { plugin, hits };
}

/** Fails unless both overrides were applied: a renamed target must not pass silently. */
export function assertApplied(hits: Hits): void {
  if (hits.runtime < 1) throw new Error("the mygo-runtime override was not applied: no import of mygo-runtime was found");
  if (hits.frames < 1) throw new Error("the frames override was not applied: no import of ccviewer's lib/frames.ts was found");
}

export async function buildCcweb(outdir: string, entry = ENTRY): Promise<Hits> {
  const { plugin, hits } = overrides();
  await buildWeb(entry, outdir, [plugin]);
  assertApplied(hits);
  return hits;
}

if (import.meta.main) {
  const hits = await buildCcweb(join(HERE, "dist"));
  console.log(`ccweb bundle built (overrides applied: mygo-runtime ${hits.runtime}x, frames ${hits.frames}x)`);
}
