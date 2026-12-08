// One artifact (spec 09 lines 85 to 93). An HTML or TSX artifact runs in the
// frame of ArtifactFrame, on its own origin; a Markdown artifact is drawn by the
// app's page from its text.

import { useCallback, useEffect, useLayoutEffect, useState } from "react";
import { shortAddress, type ViewWidth } from "../../lib/artifactViewer.ts";
import { refusedLink } from "../../lib/frames.ts";
import { addressToOpen, barFor, enabled, OPEN_DELAY_MS, onScreen, type RefusedBar } from "../../lib/refusedBar.ts";
import { artifactsPath, artifactTrashPath } from "../../lib/router.ts";
import { AppInfo, type Artifact, Artifacts } from "../../mygo.ts";
import { errorText } from "../context.ts";
import { showToast } from "../Toasts.tsx";
import { TopBar } from "../TopBar.tsx";
import { ArtifactFrame } from "./ArtifactFrame.tsx";
import { useArtifactData } from "./data.ts";
import { EditPopover } from "./EditPopover.tsx";
import { MarkdownView } from "./MarkdownView.tsx";
import { ViewerToolbar } from "./ViewerToolbar.tsx";

export function ViewerPage({ id }: { id: string }) {
  const load = useCallback(() => Artifacts.get(id), [id]);
  const { data, error } = useArtifactData(load);

  if (data?.state === "ok" && data.artifact) return <Viewer artifact={data.artifact} itemsDir={data.itemsDir} />;

  return (
    <>
      <TopBar crumbs={[{ label: "Artifacts", href: artifactsPath() }, { label: id }]} />
      <div className="content">
        {!data && !error && <p className="muted">Loading…</p>}
        {!data && error && (
          <p className="error" role="alert">
            Error: {error}
          </p>
        )}
        {data?.state === "not_found" && (
          <>
            <p className="error" role="alert">
              Artifact not found
            </p>
            <a href={artifactsPath()}>Back to Artifacts</a>
          </>
        )}
        {data?.state === "trashed" && (
          <>
            <p>This artifact is in the Trash.</p>
            <a href={artifactTrashPath()}>Open Trash</a>
          </>
        )}
      </div>
    </>
  );
}

// The width of the frame is kept for as long as the app's page is, and no
// longer (spec 09 line 87).
let chosenView: ViewWidth = "fit";

function Viewer({ artifact, itemsDir }: { artifact: Artifact; itemsDir: string }) {
  const [view, setView] = useState<ViewWidth>(chosenView);
  // A new number puts a new frame in place of the old one.
  const [loads, setLoads] = useState(0);
  const [editing, setEditing] = useState<{ artifact: Artifact; start: "title" | "description" } | null>(null);
  const [refused, setRefused] = useState<RefusedBar | null>(null);
  const framed = artifact.kind !== "md";

  // R13: what the frame was refused. The page has no other frame, and its
  // policy lets this one load nothing from the web. Before the frame is there.
  useLayoutEffect(() => {
    if (!framed) return;
    const onViolation = (event: SecurityPolicyViolationEvent) => {
      const link = refusedLink(event);
      // One bar: the latest takes the place of the one before.
      if (link) setRefused((before) => barFor(before, link));
    };
    document.addEventListener("securitypolicyviolation", onViolation);
    return () => document.removeEventListener("securitypolicyviolation", onViolation);
  }, [framed]);

  // R13: the delay of "Open site in browser", after each change of the bar. It starts
  // once the change has been drawn: the artifact can keep the page busy before
  // that, and nothing is drawn while the window is hidden.
  useEffect(() => {
    if (!refused || refused.ready) return;
    if (refused.shownAt === null) {
      // The second frame from here comes after the first has been drawn.
      let frame = requestAnimationFrame(() => {
        frame = requestAnimationFrame(() => setRefused((now) => onScreen(now, refused, performance.now())));
      });
      return () => cancelAnimationFrame(frame);
    }
    const timer = setTimeout(() => setRefused((now) => enabled(now, refused)), OPEN_DELAY_MS);
    return () => clearTimeout(timer);
  }, [refused]);

  const open = (drawn: RefusedBar, clicked: number) => {
    // Also refused here, not by the disabled button alone.
    const url = addressToOpen(drawn, clicked, performance.now());
    if (url === null) return;
    setRefused(null);
    // The click of the user, in the app's own page.
    AppInfo.openExternal(url).catch((error) => showToast(errorText(error)));
  };

  return (
    <div className={framed ? "viewer viewer-framed" : "viewer"}>
      <ViewerToolbar
        artifact={artifact}
        itemsDir={itemsDir}
        view={view}
        onView={(next) => {
          chosenView = next;
          setView(next);
        }}
        onReload={() => {
          setRefused(null);
          setLoads((n) => n + 1);
        }}
        onEdit={(start) => setEditing({ artifact, start })}
      />
      {refused && (
        <div className="viewer-refused" role="status">
          <span className="viewer-refused-body">
            <span className="viewer-refused-text">
              This artifact tried to open <strong>{refused.link.host}</strong> — {shortAddress(refused.link.url)}
            </span>
            {/* The webview gives this page the origin of the link only. */}
            <span className="viewer-refused-hint muted">For the exact link, use "Open in new window" and click it there.</span>
          </span>
          <button
            type="button"
            className="button"
            disabled={!refused.ready}
            onClick={(event) => open(refused, event.timeStamp)}
          >
            Open site in browser
          </button>
          <button type="button" className="button" onClick={() => setRefused(null)}>
            Dismiss
          </button>
        </div>
      )}
      {framed ? (
        <div className="viewer-stage" data-view={view}>
          <ArtifactFrame key={loads} id={artifact.id} />
        </div>
      ) : (
        <MarkdownView id={artifact.id} />
      )}
      {editing && <EditPopover artifact={editing.artifact} start={editing.start} onClose={() => setEditing(null)} />}
    </div>
  );
}
