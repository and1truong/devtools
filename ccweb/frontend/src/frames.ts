// ccweb's override of ccviewer's src/lib/frames.ts (build.ts replaces the import
// of it from ccviewer's sources). The R13 part is ccviewer's own; what may go
// into a frame is not: an artifact's origin is http://h<16 hex>.localhost:<port>
// with the app's own port (docs/ccweb/02-security.md WR9). pagePattern below is
// the only place of the frontend that spells the host; its Go twin is
// ccweb/internal/artifacthost.

export { refusedLink } from "../../../ccviewer/frontend/src/lib/frames.ts";
export type { RefusedLink, Violation } from "../../../ccviewer/frontend/src/lib/frames.ts";

const cache = new Map<string, RegExp>();

function pagePattern(port: string): RegExp | null {
  if (!/^[0-9]{1,5}$/.test(port)) return null;
  let pattern = cache.get(port);
  if (!pattern) cache.set(port, (pattern = new RegExp(`^http://h[0-9a-f]{16}\\.localhost:${port}/a/`)));
  return pattern;
}

/**
 * The address if it is a page of an artifact on this app's port, else null: show
 * no frame then. The "/" after the port ends the host, so nothing after it can
 * name another origin.
 */
export function artifactFrameURL(url: string, port: string = typeof location === "undefined" ? "" : location.port): string | null {
  return pagePattern(port)?.test(url) ? url : null;
}
