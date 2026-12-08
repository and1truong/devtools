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
