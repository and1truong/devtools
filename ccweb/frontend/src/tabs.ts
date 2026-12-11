// The one place that opens a browser tab (docs/ccweb/00-overview.md D6, the
// single exception to ccviewer's R7 rule, scanned by security.test.ts).
//
// Only a path of the app's own pages, or of the artifact tab route, and with
// noopener: the new tab gets no handle on this one. Callers call it
// synchronously from a click, with nothing awaited before: a browser blocks a
// tab opened after an await.

import { checkRoute } from "./route.ts";

// /open/artifact/<id> and, with a file of it, ?file=<encodeURIComponent value>.
const ARTIFACT_TAB = /^\/open\/artifact\/[a-z0-9-]+(?:\?file=[A-Za-z0-9%._~!*'()-]*)?$/;

/** True for a path a tab may be opened at. */
export function tabPath(path: string): boolean {
  return checkRoute(path) || ARTIFACT_TAB.test(path);
}

/** Opens the path in a new tab. Throws for any other path. */
export function openTab(path: string): void {
  if (!tabPath(path)) throw new Error("bad route");
  window.open(path, "_blank", "noopener,noreferrer");
}
