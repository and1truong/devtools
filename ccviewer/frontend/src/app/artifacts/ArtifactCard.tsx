// One artifact of the list, as a card of the grid or a row (spec 09 lines 61
// and 63). The card is not a link: a click or Enter opens the viewer, with Cmd
// or Ctrl in another window.

import { type KeyboardEvent, type MouseEvent, useEffect, useRef, useState } from "react";
import { cardDate, cardTags, itemPath, KIND_BADGES } from "../../lib/artifactFilters.ts";
import { tagKey } from "../../lib/fold.ts";
import { wrapIndex } from "../../lib/keys.ts";
import { artifactPath } from "../../lib/router.ts";
import type { ArtifactLayout } from "../../lib/storage.ts";
import { AppInfo, type Artifact, Artifacts } from "../../mygo.ts";
import { errorText, trapTab, useApp, useOverlay } from "../context.ts";
import { showToast } from "../Toasts.tsx";
import { moveToTrash } from "./ConfirmTrash.tsx";
import { Thumbnail } from "./Thumbnail.tsx";

export function ArtifactCard({
  artifact,
  layout,
  url,
  itemsDir,
  selected,
  onToggleTag,
  onEdit,
}: {
  artifact: Artifact;
  layout: ArtifactLayout;
  /** The address of the page, for the thumbnail of an HTML artifact. */
  url: string | undefined;
  itemsDir: string;
  /** The keys of the selected tags. */
  selected: ReadonlySet<string>;
  onToggleTag(tag: string): void;
  onEdit(): void;
}) {
  const { router } = useApp();
  const path = artifactPath(artifact.id);
  const { shown, more } = cardTags(artifact.tags, layout);

  const open = (event?: MouseEvent | KeyboardEvent) => {
    if (path === null) return;
    if (event?.metaKey || event?.ctrlKey) AppInfo.openWindow(path).catch((error) => showToast(errorText(error)));
    else router.navigate(path);
  };

  return (
    <article
      className="art-card"
      tabIndex={0}
      aria-label={artifact.title}
      onClick={(event) => {
        // What is clickable inside the card does its own thing.
        if ((event.target as Element).closest("a, button, .menu-host")) return;
        open(event);
      }}
      onKeyDown={(event) => {
        if (event.target === event.currentTarget && event.key === "Enter") open(event);
      }}
    >
      <Thumbnail artifact={artifact} url={url} />
      <div className="art-body">
        <div className="art-title">
          <span className="art-badge">{KIND_BADGES[artifact.kind] ?? artifact.kind}</span>
          <strong>{artifact.title}</strong>
        </div>
        {artifact.description ? (
          <p className="art-description">{artifact.description}</p>
        ) : (
          <p className="art-description muted">
            No description.{" "}
            <button
              type="button"
              className="link-button"
              onClick={(event) => {
                // WebKit gives a clicked button no focus; the drawer returns it here.
                event.currentTarget.focus();
                onEdit();
              }}
            >
              Add one
            </button>
          </p>
        )}
        {shown.length > 0 && (
          <div className="chips">
            {shown.map((tag) => (
              <button
                key={tag}
                type="button"
                className="chip chip-button art-chip"
                aria-pressed={selected.has(tagKey(tag))}
                onClick={() => onToggleTag(tag)}
              >
                {tag}
              </button>
            ))}
            {more > 0 && <span className="chip">+{more}</span>}
          </div>
        )}
        <div className="art-foot">
          <span>{cardDate(artifact.createdAt)}</span>
          <code className="art-id">{artifact.id}</code>
          <CardMenu artifact={artifact} itemsDir={itemsDir} onOpen={() => open()} onEdit={onEdit} />
        </div>
      </div>
    </article>
  );
}

function CardMenu({
  artifact,
  itemsDir,
  onOpen,
  onEdit,
}: {
  artifact: Artifact;
  itemsDir: string;
  onOpen(): void;
  onEdit(): void;
}) {
  const [open, setOpen] = useState(false);
  const host = useRef<HTMLSpanElement>(null);
  const button = useRef<HTMLButtonElement>(null);

  const openWindow = () => Artifacts.openWindow(artifact.id).catch((error) => showToast(errorText(error)));
  const copyPath = () =>
    AppInfo.copyText(itemPath(itemsDir, artifact.id, artifact.entry)).catch(() => showToast("Could not copy the path"));
  const items: [string, () => void][] = [
    ["Open", onOpen],
    // The spec's "Open in new tab": a window of its own here (decision B).
    ["Open in new window", () => void openWindow()],
    ["Edit details", onEdit],
    ["Copy path", () => void copyPath()],
    ["Move to Trash…", () => void moveToTrash(artifact, itemsDir)],
  ];

  // Closes, giving the button the focus back, which what follows returns to.
  const close = () => {
    setOpen(false);
    button.current?.focus();
  };

  return (
    <span className="menu-host art-menu-host" ref={host}>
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

function Menu({
  items,
  host,
  onClose,
  onDismiss,
  onChoose,
}: {
  items: [string, () => void][];
  host: { current: HTMLElement | null };
  onClose(): void;
  /** Closes for a click elsewhere, which keeps the focus. */
  onDismiss(): void;
  onChoose(run: () => void): void;
}) {
  const menu = useRef<HTMLDivElement>(null);
  const dismiss = useRef(onDismiss);
  dismiss.current = onDismiss;
  useOverlay(onClose);

  useEffect(() => {
    menu.current?.querySelector("button")?.focus();
    const onPointerDown = (event: PointerEvent) => {
      if (event.target instanceof Node && !host.current?.contains(event.target)) dismiss.current();
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [host]);

  return (
    <div
      ref={menu}
      className="menu art-menu"
      role="menu"
      tabIndex={-1}
      onKeyDown={(event) => {
        trapTab(event);
        if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
        event.preventDefault();
        const buttons = [...event.currentTarget.querySelectorAll("button")];
        const at = buttons.indexOf(document.activeElement as HTMLButtonElement);
        const step = event.key === "ArrowDown" ? 1 : -1;
        buttons[at < 0 ? 0 : wrapIndex(at + step, buttons.length)]?.focus();
      }}
    >
      {items.map(([label, run]) => (
        <button key={label} type="button" className="menu-item" role="menuitem" onClick={() => onChoose(run)}>
          {label}
        </button>
      ))}
    </div>
  );
}
