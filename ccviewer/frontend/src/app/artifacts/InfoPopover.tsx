// The details of an artifact behind the circled i of the viewer's toolbar (spec
// 09 line 87): shown while it is hovered or focused, and kept open by a click.

import { type MouseEvent, useReducer, useRef } from "react";
import { createdTime } from "../../lib/artifactEdit.ts";
import { itemPath } from "../../lib/artifactFilters.ts";
import { nextDetails, sizeLine, typeLine } from "../../lib/artifactViewer.ts";
import { tildePath } from "../../lib/formats.ts";
import type { Artifact } from "../../mygo.ts";
import { trapTab, useDismissOutside, useOverlay } from "../context.ts";

export function InfoPopover({
  artifact,
  itemsDir,
  onAddDescription,
}: {
  artifact: Artifact;
  itemsDir: string;
  onAddDescription(): void;
}) {
  const [state, send] = useReducer(nextDetails, "closed");
  const open = state !== "closed";
  const host = useRef<HTMLSpanElement>(null);
  const button = useRef<HTMLButtonElement>(null);

  // The button gets the focus back first: that opens them, then this closes.
  useOverlay(() => {
    button.current?.focus();
    send({ type: "dismiss" });
  }, open);
  useDismissOutside(host, () => send({ type: "dismiss" }), open);

  const focused = () => host.current?.contains(document.activeElement) ?? false;

  return (
    <span
      ref={host}
      className="viewer-info menu-host"
      onMouseEnter={() => send({ type: "enter" })}
      onMouseLeave={() => send({ type: "leave", held: focused() })}
      onFocus={() => send({ type: "enter" })}
      onBlur={(event) => {
        if (event.currentTarget.contains(event.relatedTarget)) return;
        send({ type: "leave", held: event.currentTarget.matches(":hover") });
      }}
      onKeyDown={state === "pinned" ? trapTab : undefined}
    >
      <button
        ref={button}
        type="button"
        className="icon-button"
        aria-label="Details"
        aria-haspopup="dialog"
        aria-expanded={open}
        onClick={(event: MouseEvent<HTMLButtonElement>) => {
          // WebKit gives a clicked button no focus; Esc and Tab start here.
          event.currentTarget.focus();
          send({ type: "click" });
        }}
      >
        ⓘ
      </button>
      {open && (
        <div className="menu info-popover" role="dialog" aria-label="Details" tabIndex={-1}>
          <strong className="info-title">{artifact.title}</strong>
          {artifact.description ? (
            <p className="info-description">{artifact.description}</p>
          ) : (
            <p className="muted">
              No description{" "}
              <button
                type="button"
                className="link-button"
                onClick={() => {
                  send({ type: "dismiss" });
                  onAddDescription();
                }}
              >
                Add description
              </button>
            </p>
          )}
          {artifact.tags.length > 0 && (
            <div className="chips">
              {artifact.tags.map((tag) => (
                <span key={tag} className="chip">
                  {tag}
                </span>
              ))}
            </div>
          )}
          <dl className="facts">
            <dt>Created</dt>
            <dd>{createdTime(artifact.createdAt)}</dd>
            <dt>Type</dt>
            <dd>{typeLine(artifact)}</dd>
            <dt>Size</dt>
            <dd>{sizeLine(artifact)}</dd>
            <dt>Path</dt>
            <dd>
              <code>{tildePath(itemPath(itemsDir, artifact.id, artifact.entry))}</code>
            </dd>
          </dl>
        </div>
      )}
    </span>
  );
}
