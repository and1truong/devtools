// What may go into a frame of the app's pages (docs/plan/04-security.md R6). The
// policy of index.html lets frames load more than artifact origins, for the
// sake of the artifact's own downloads, so the app's pages check what they put
// in a frame themselves. security.test.ts holds every frame to this.

// An artifact's own origin (R1), as Go writes it: internal/app/origins.go. The
// second form is Windows. The "/" ends the host, so nothing after it can name
// another origin.
const ARTIFACT_PAGE = /^(?:artifact:\/\/h[0-9a-f]{16}|http:\/\/h[0-9a-f]{16}\.artifact\.localhost)\/a\//;

/** The address if it is a page of an artifact, else null: show no frame then. */
export function artifactFrameURL(url: string): string | null {
  return ARTIFACT_PAGE.test(url) ? url : null;
}

// ---- What the viewer frame was refused (R13) ----

/** The parts of a securitypolicyviolation event that the decision reads. */
export interface Violation {
  effectiveDirective: string;
  blockedURI: string;
  disposition: string;
}

export interface RefusedLink {
  /** The address as a browser reads it. */
  url: string;
  host: string;
}

/**
 * The address to offer in the viewer's "tried to open" bar, or null for a
 * violation that shows none: only a frame refused (frame-src) a web address.
 * Only the viewer may ask, while its frame is the one frame of the page: the
 * app's own page puts nothing but that artifact into a frame, so what is
 * refused there is where the frame wanted to go. The address comes from the
 * artifact: it is shown and, at a click of the user, opened, nothing more.
 */
export function refusedLink({ effectiveDirective, blockedURI, disposition }: Violation): RefusedLink | null {
  if (effectiveDirective !== "frame-src" || disposition !== "enforce") return null;
  // A browser may report no more than the scheme: that is not an address.
  if (!/^https?:\/\/[^/?#]/i.test(blockedURI)) return null;
  let url: URL;
  try {
    url = new URL(blockedURI);
  } catch {
    return null;
  }
  return url.host ? { url: url.href, host: url.host } : null;
}
