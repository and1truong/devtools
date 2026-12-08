// Where the create form takes its file, folder or zip: the states idle, drag
// over, selected and error (spec 09 line 71). Names, paths, notes and errors are
// those of what the user chose: plain text all of them.

import { onFileDrop } from "mygo-runtime";
import { useEffect, useRef, useState } from "react";
import { KIND_BADGES } from "../../lib/artifactFilters.ts";
import { detected, type Failure, summaryLine } from "../../lib/createForm.ts";
import type { ArtifactInspection } from "../../mygo.ts";
import { FileTree } from "./FileTree.tsx";

/**
 * Takes the files dropped anywhere on the page, and tells whether some are held
 * over it. Their paths come from Go, which has noted them first: the app imports
 * no path it did not hand out itself. The page's own events do not tell them.
 */
export function useFileDrop(take: (paths: string[]) => void): boolean {
  const [dragging, setDragging] = useState(false);
  const latest = useRef(take);
  latest.current = take;

  useEffect(() => {
    // Every element entered is also left, so the drag is over the page while
    // more were entered than left.
    let depth = 0;
    const files = (event: DragEvent) => event.dataTransfer?.types.includes("Files") ?? false;
    const over = (next: number) => {
      depth = Math.max(0, next);
      setDragging(depth > 0);
    };
    const onDrag = (event: DragEvent) => {
      if (!files(event)) return;
      event.preventDefault();
      if (event.type === "dragenter") over(depth + 1);
    };
    const onLeave = (event: DragEvent) => {
      if (files(event)) over(depth - 1);
    };
    const onDrop = (event: DragEvent) => {
      if (files(event)) event.preventDefault();
      over(0);
    };
    document.addEventListener("dragenter", onDrag);
    document.addEventListener("dragover", onDrag);
    document.addEventListener("dragleave", onLeave);
    document.addEventListener("drop", onDrop);
    const stop = onFileDrop(({ paths }) => {
      if (paths.length > 0) latest.current(paths);
    });
    return () => {
      document.removeEventListener("dragenter", onDrag);
      document.removeEventListener("dragover", onDrag);
      document.removeEventListener("dragleave", onLeave);
      document.removeEventListener("drop", onDrop);
      stop();
    };
  }, []);

  return dragging;
}

export type PickMode = "file" | "folder";

export function DropZone({
  dragging,
  reading,
  chosen,
  failure,
  warnings,
  busy,
  onPick,
  onClear,
}: {
  dragging: boolean;
  /** What was chosen is being looked at. */
  reading: boolean;
  chosen: ArtifactInspection | null;
  /** Stays beside what is chosen when creating it failed. */
  failure: Failure | null;
  /** About the imports of a component; they stop nothing. */
  warnings: string[];
  /** Uploading: nothing else can be chosen. */
  busy: boolean;
  onPick(mode: PickMode): void;
  onClear(): void;
}) {
  const pickButtons = (
    <div className="drop-buttons">
      <button type="button" className="button" disabled={busy} onClick={() => onPick("file")}>
        Choose file
      </button>
      <button type="button" className="button" disabled={busy} onClick={() => onPick("folder")}>
        Choose folder
      </button>
    </div>
  );
  const error = failure && (
    <div className="drop-error" role="alert">
      <strong>{failure.message}</strong>
      {failure.secondary && <span>{failure.secondary}</span>}
      {!chosen && pickButtons}
    </div>
  );

  if (dragging && !busy) {
    return (
      <div className="drop-zone drop-zone-over">
        <strong>Release to upload</strong>
        <span className="muted">File, folder or .zip</span>
      </div>
    );
  }
  if (reading) {
    return (
      <div className="drop-zone">
        <span className="muted" role="status">
          Reading…
        </span>
      </div>
    );
  }
  if (!chosen) {
    if (error) return error;
    return (
      <div className="drop-zone">
        <strong>Drop a file, folder or zip here</strong>
        <ul className="drop-hints muted">
          <li>An .html, .md or .tsx file</li>
          <li>A folder with an index.html, index.md or index.tsx</li>
          <li>A .zip file</li>
        </ul>
        {pickButtons}
      </div>
    );
  }
  return (
    <>
      <div className="drop-zone drop-chosen">
        <div className="drop-chosen-head">
          <strong>{chosen.name}</strong>
          <span className="art-badge">{KIND_BADGES[chosen.kind] ?? chosen.kind}</span>
          <span className="drop-chosen-actions">
            <button
              type="button"
              className="button"
              disabled={busy}
              onClick={() => onPick(chosen.source === "folder" ? "folder" : "file")}
            >
              Change
            </button>
            <button type="button" className="button" aria-label="Remove" title="Remove" disabled={busy} onClick={onClear}>
              ×
            </button>
          </span>
        </div>
        <span>Detected: {detected(chosen.kind)}</span>
        <span className="muted">{summaryLine(chosen)}</span>
        {chosen.source !== "file" && <FileTree files={chosen.files} entry={chosen.entry} total={chosen.fileCount} />}
        {chosen.notes.map((note, i) => (
          <p key={i} className="drop-note">
            {note}
          </p>
        ))}
        {warnings.length > 0 && (
          <ul className="drop-warnings">
            {warnings.map((warning) => (
              <li key={warning}>{warning}</li>
            ))}
          </ul>
        )}
      </div>
      {error}
    </>
  );
}
