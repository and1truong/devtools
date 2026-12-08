// What the artifact will look like, and where it will be (spec 09 line 75).
//
// An HTML upload is untrusted content shown by the app's own page, so it goes
// into a frame as srcdoc with a sandbox that is empty and written out
// (docs/plan/04-security.md R4): no script, an opaque origin, no form, popup or
// navigation of the page. The frame takes over the app page's content security
// policy, so nothing remote loads. As on a card, it can be neither clicked nor
// reached with the keyboard, which also lets a drop on it reach the page.
// security.test.ts holds this file to these rules.

import { fileSize } from "../../lib/artifactEdit.ts";
import { otherFiles } from "../../lib/createForm.ts";
import { storedPath } from "../../lib/slugForm.ts";
import type { ArtifactInspection } from "../../mygo.ts";
import { MarkdownThumbnail, PAGE_HEIGHT, PAGE_WIDTH, usePageScale } from "./Thumbnail.tsx";

export function PreviewPane({
  chosen,
  failed,
  title,
}: {
  chosen: ArtifactInspection | null;
  /** What was last chosen cannot be an artifact. */
  failed: boolean;
  title: string;
}) {
  if (!chosen) {
    return (
      <aside className="create-preview" aria-label="Preview">
        <p className="muted create-preview-empty">
          {failed ? "No valid artifact yet" : "A preview appears here once you choose something"}
        </p>
      </aside>
    );
  }
  const others = otherFiles(chosen.fileCount);
  return (
    <aside className="create-preview" aria-label="Preview">
      {chosen.kind === "html" ? (
        <PagePreview html={chosen.previewHTML} />
      ) : chosen.kind === "md" ? (
        <MarkdownThumbnail preview={chosen.mdPreview} />
      ) : (
        <pre className="create-code">{chosen.tsxHead}</pre>
      )}
      <p>
        {chosen.name} · {fileSize(chosen.size)}
      </p>
      <p>
        <code>{storedPath(title, chosen.name, chosen.entry)}</code>
      </p>
      {others && <p className="muted">{others}</p>}
      {chosen.kind === "tsx" && <p className="muted">Rendered in the viewer after upload</p>}
    </aside>
  );
}

function PagePreview({ html }: { html: string }) {
  const { box, scale } = usePageScale();
  return (
    <div className="thumb thumb-page create-page" ref={box} aria-hidden="true" inert>
      {scale > 0 && (
        <iframe
          title="Preview"
          sandbox=""
          referrerPolicy="no-referrer"
          tabIndex={-1}
          width={PAGE_WIDTH}
          height={PAGE_HEIGHT}
          style={{ transform: `scale(${scale})` }}
          srcDoc={html}
        />
      )}
    </div>
  );
}
