// The picture of an artifact on a card (spec 09 line 61). An HTML artifact is
// its own page, small, in a frame that runs no scripts (docs/plan/04-security.md
// R4). Its content is untrusted: nothing but an artifact origin goes into the
// frame (R6), and it can be neither clicked nor reached with the keyboard. The
// others are drawn from what the app knows of them, as plain text.
// security.test.ts holds this file to these rules.

import { useLayoutEffect, useRef, useState } from "react";
import { artifactFrameURL } from "../../lib/frames.ts";
import type { Artifact, MDPreview } from "../../mygo.ts";

/** The size of the window an HTML page is shown in before it is scaled down. */
export const PAGE_WIDTH = 1280;
export const PAGE_HEIGHT = 800;

export function Thumbnail({ artifact, url }: { artifact: Artifact; url: string | undefined }) {
  if (artifact.kind === "html") return <PageThumbnail url={url} />;
  if (artifact.kind === "md") return <MarkdownThumbnail preview={artifact.mdPreview} />;
  return (
    <div className="thumb thumb-tile" aria-hidden="true">
      <strong>React component</strong>
      <code>{artifact.entry}</code>
    </div>
  );
}

export function MarkdownThumbnail({ preview }: { preview: MDPreview | undefined }) {
  const { title = "", para = "", heads = [] } = preview ?? {};
  return (
    <div className="thumb thumb-text" aria-hidden="true">
      {title && <strong>{title}</strong>}
      {para && <span className="thumb-para">{para}</span>}
      {heads.slice(0, 3).map((head, i) => (
        <span key={i} className="thumb-head">
          {head}
        </span>
      ))}
    </div>
  );
}

/** A box, and what a page of PAGE_WIDTH must be scaled by to fit its width. */
export function usePageScale() {
  const box = useRef<HTMLDivElement>(null);
  // 0 until the box is measured: no page is shown at full size.
  const [scale, setScale] = useState(0);
  useLayoutEffect(() => {
    const element = box.current;
    if (!element) return;
    const measure = () => setScale(element.clientWidth / PAGE_WIDTH);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, []);
  return { box, scale };
}

function PageThumbnail({ url }: { url: string | undefined }) {
  const { box, scale } = usePageScale();
  return (
    <div className="thumb thumb-page" ref={box} aria-hidden="true" inert>
      {url !== undefined && artifactFrameURL(url) !== null && scale > 0 && (
        <iframe
          title="Thumbnail"
          sandbox="allow-same-origin"
          referrerPolicy="no-referrer"
          loading="lazy"
          tabIndex={-1}
          width={PAGE_WIDTH}
          height={PAGE_HEIGHT}
          style={{ transform: `scale(${scale})` }}
          src={artifactFrameURL(url)!}
        />
      )}
    </div>
  );
}
