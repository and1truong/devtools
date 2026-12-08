// The body of a Markdown artifact (spec 09 lines 91 and 93): its text, asked of
// the app, as the strict renderer draws it, with its table of contents. The
// document is untrusted: lib/markdown decides every address in it, and
// docs/plan/04-security.md R14 what the app's page loads and opens.

import { useEffect, useMemo, useRef, useState } from "react";
import { contentsOf } from "../../lib/artifactViewer.ts";
import { type MarkdownDoc, parseMarkdown } from "../../lib/markdown/parse.ts";
import { artifactFile } from "../../lib/markdown/urls.ts";
import { AppInfo, Artifacts } from "../../mygo.ts";
import { errorText } from "../context.ts";
import { MarkdownBody } from "../Markdown.tsx";
import { showToast } from "../Toasts.tsx";
import { Toc } from "./Toc.tsx";

type Loaded = { doc: MarkdownDoc; base: string; truncated: boolean } | { error: string };

export function MarkdownView({ id }: { id: string }) {
  const [loaded, setLoaded] = useState<Loaded | null>(null);

  // The files of an artifact never change: asked once.
  useEffect(() => {
    let stopped = false;
    // Relative addresses are those of the artifact's own origin, which only Go
    // knows.
    Promise.all([Artifacts.source(id), AppInfo.artifactURL(id)]).then(
      ([source, base]) =>
        !stopped && setLoaded({ doc: parseMarkdown(source.text, { base }), base, truncated: source.truncated }),
      (error: unknown) => !stopped && setLoaded({ error: errorText(error) }),
    );
    return () => {
      stopped = true;
    };
  }, [id]);

  if (!loaded) return <p className="content muted">Loading…</p>;
  if ("error" in loaded) {
    return (
      <p className="content error" role="alert">
        Error: {loaded.error}
      </p>
    );
  }
  return <Document id={id} {...loaded} />;
}

function Document({ id, doc, base, truncated }: { id: string; doc: MarkdownDoc; base: string; truncated: boolean }) {
  const root = useRef<HTMLDivElement>(null);
  const headings = useMemo(() => contentsOf(doc.headings), [doc]);
  // The same element while the page around it changes: a long document is not
  // drawn again.
  const body = useMemo(() => {
    // A link to another file of the artifact opens it in the window that calls
    // nothing of the app. Go checks the path again.
    const openFile = (href: string) => {
      const file = artifactFile(href, base);
      if (file === null) return;
      Artifacts.openWindow(id, file).catch((error) => showToast(errorText(error)));
    };
    return <MarkdownBody doc={doc} onFile={openFile} />;
  }, [id, doc, base]);

  return (
    <div className="viewer-doc">
      <Toc headings={headings} root={root} />
      <div className="viewer-page" ref={root}>
        {truncated && (
          <p className="viewer-notice" role="status">
            This document is too long to show whole: only its start is shown.
          </p>
        )}
        {body}
      </div>
    </div>
  );
}
