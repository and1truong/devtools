// The toolbar of the viewer, in place of the top bar (spec 09 line 87).

import { type MouseEvent, useRef, useState } from "react";
import { cardTags, itemPath, KIND_BADGES } from "../../lib/artifactFilters.ts";
import { VIEW_WIDTHS, type ViewWidth } from "../../lib/artifactViewer.ts";
import { artifactsPath } from "../../lib/router.ts";
import { AppInfo, type Artifact, Artifacts } from "../../mygo.ts";
import { errorText, useApp } from "../context.ts";
import { showToast } from "../Toasts.tsx";
import { Menu } from "./ArtifactCard.tsx";
import { moveToTrash } from "./ConfirmTrash.tsx";
import { previousList } from "./data.ts";
import { InfoPopover } from "./InfoPopover.tsx";

export function ViewerToolbar({
  artifact,
  itemsDir,
  view,
  onView,
  onReload,
  onEdit,
}: {
  artifact: Artifact;
  itemsDir: string;
  view: ViewWidth;
  onView(view: ViewWidth): void;
  onReload(): void;
  /** Opens the edit popover at a field. */
  onEdit(start: "title" | "description"): void;
}) {
  const { router } = useApp();
  const edit = useRef<HTMLButtonElement>(null);
  // A Markdown artifact is not in a frame: it has no width to choose and
  // nothing to load again.
  const framed = artifact.kind !== "md";
  const { shown, more } = cardTags(artifact.tags, "grid");

  const openWindow = (...file: string[]) =>
    void Artifacts.openWindow(artifact.id, ...file).catch((error) => showToast(errorText(error)));
  const copyPath = () =>
    void AppInfo.copyText(itemPath(itemsDir, artifact.id, artifact.entry)).catch(() => showToast("Could not copy the path"));
  const trash = (event: MouseEvent<HTMLButtonElement>) => {
    // WebKit gives a clicked button no focus; the dialog returns it here.
    event.currentTarget.focus();
    const onScreen = router.tokens.take();
    // Not from a screen the user has since gone to.
    void moveToTrash(artifact, itemsDir, () => {
      if (onScreen()) router.navigate(previousList());
    });
  };

  const items: [string, () => void][] = [];
  if (framed) items.push(["Reload", onReload]);
  // The entry file, which the scheme serves as text (spec 09 line 53).
  if (artifact.kind === "tsx") items.push(["View source", () => openWindow(artifact.entry)]);
  items.push(["Copy path", copyPath]);

  return (
    <header className="topbar viewer-toolbar">
      <div className="viewer-title">
        <button
          type="button"
          className="icon-button"
          aria-label="Back to Artifacts"
          title="Back to Artifacts"
          onClick={() => router.navigate(previousList())}
        >
          ←
        </button>
        <h1 title={artifact.title}>{artifact.title}</h1>
        <InfoPopover
          artifact={artifact}
          itemsDir={itemsDir}
          onAddDescription={() => {
            // Where the focus returns when the popover closes.
            edit.current?.focus();
            onEdit("description");
          }}
        />
        <span className="art-badge">{KIND_BADGES[artifact.kind] ?? artifact.kind}</span>
        <div className="viewer-tags">
          {shown.map((tag) => (
            <button
              key={tag}
              type="button"
              className="chip chip-button art-chip"
              onClick={() => router.navigate(artifactsPath("", [tag]))}
            >
              {tag}
            </button>
          ))}
          {more > 0 && <span className="chip">+{more}</span>}
        </div>
      </div>
      <div className="topbar-actions">
        {framed && (
          <div className="art-layout" role="group" aria-label="View width">
            {VIEW_WIDTHS.map(([value, label, tooltip]) => (
              <button
                key={value}
                type="button"
                className="button"
                title={tooltip}
                aria-pressed={view === value}
                onClick={() => onView(value)}
              >
                {label}
              </button>
            ))}
          </div>
        )}
        {/* The spec's "Open in new tab": a window of its own here (decision B). */}
        <button type="button" className="button" onClick={() => openWindow()}>
          Open in new window
        </button>
        <button
          ref={edit}
          type="button"
          className="button"
          onClick={(event) => {
            event.currentTarget.focus();
            onEdit("title");
          }}
        >
          Edit
        </button>
        <button type="button" className="button" onClick={trash}>
          Move to Trash
        </button>
        <MoreMenu items={items} />
      </div>
    </header>
  );
}

function MoreMenu({ items }: { items: [string, () => void][] }) {
  const [open, setOpen] = useState(false);
  const host = useRef<HTMLSpanElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  // Closes, giving the button the focus back.
  const close = () => {
    setOpen(false);
    button.current?.focus();
  };
  return (
    <span className="menu-host art-menu-host viewer-menu" ref={host}>
      <button
        ref={button}
        type="button"
        className="icon-button"
        aria-label="More actions"
        title="More actions"
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
      >
        …
      </button>
      {open && (
        <Menu
          items={items}
          host={host}
          onClose={close}
          onDismiss={() => setOpen(false)}
          onChoose={(run) => {
            close();
            run();
          }}
        />
      )}
    </span>
  );
}
