// The project chip of a session and its menu (G5 item 3.2).

import { useEffect, useRef, useState } from "react";
import { automaticLabel, projectChoices } from "../../lib/sessionEdit.ts";
import { nameKey } from "../../lib/sessionFilters.ts";
import { sourceOfFile } from "../../lib/source.ts";
import { type Detail, type Project, Projects } from "../../mygo.ts";
import { errorText, useOverlay } from "../context.ts";
import { promptDialog } from "../Dialogs.tsx";
import { showToast } from "../Toasts.tsx";

/** The longest name a project may have. */
export const MAX_NAME = 80;

export function ProjectMenu({ detail, reload }: { detail: Detail; reload(): Promise<void> }) {
  const [open, setOpen] = useState(false);
  const host = useRef<HTMLSpanElement>(null);
  const chip = useRef<HTMLButtonElement>(null);
  const close = () => {
    setOpen(false);
    chip.current?.focus();
  };

  // "" returns the session to the project of its working directory.
  const choose = async (name: string) => {
    close();
    try {
      await Projects.setSessionProject(sourceOfFile(detail.file), detail.id, name);
    } catch (error) {
      showToast(`Error: ${errorText(error)}`);
      return;
    }
    await reload();
  };

  const create = async () => {
    close();
    const name = (await promptDialog({ message: "New project name:", maxLength: MAX_NAME }))?.trim();
    if (name) await choose(name);
  };

  const classes = ["chip", "chip-project", "chip-button"];
  if (detail.projectDerived) classes.push("derived");
  return (
    <span className="menu-host" ref={host}>
      <button
        ref={chip}
        type="button"
        className={classes.join(" ")}
        aria-haspopup="true"
        aria-expanded={open}
        title="Change project"
        onClick={() => setOpen(!open)}
      >
        {detail.project || "No project"} ▾
      </button>
      {open && (
        <Menu
          detail={detail}
          host={host.current}
          onClose={close}
          onDismiss={() => setOpen(false)}
          onChoose={(name) => void choose(name)}
          onNew={() => void create()}
        />
      )}
    </span>
  );
}

function Menu({
  detail,
  host,
  onClose,
  onDismiss,
  onChoose,
  onNew,
}: {
  detail: Detail;
  host: HTMLElement | null;
  /** Closes, giving the chip the focus back. */
  onClose(): void;
  /** Closes for a click elsewhere, which keeps the focus. */
  onDismiss(): void;
  onChoose(name: string): void;
  onNew(): void;
}) {
  const [projects, setProjects] = useState<Project[] | null>(null);
  const [search, setSearch] = useState("");
  useOverlay(onClose);

  useEffect(() => {
    let stopped = false;
    Projects.list(sourceOfFile(detail.file)).then(
      (all) => !stopped && setProjects(all),
      (error) => !stopped && showToast(`Error: ${errorText(error)}`),
    );
    return () => {
      stopped = true;
    };
  }, []);

  useEffect(() => {
    const onPointerDown = (event: PointerEvent) => {
      if (event.target instanceof Node && !host?.contains(event.target)) onDismiss();
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [host, onDismiss]);

  const item = (label: string, checked: boolean, choose: () => void, key = label) => (
    <button key={key} type="button" className="menu-item" role="menuitemradio" aria-checked={checked} onClick={choose}>
      <span className="menu-check" aria-hidden="true">
        {checked ? "✓" : ""}
      </span>
      {label}
    </button>
  );

  return (
    <div className="menu">
      <input
        className="text-input"
        aria-label="Search projects"
        placeholder="Search projects…"
        autoComplete="off"
        spellCheck={false}
        autoFocus
        value={search}
        onChange={(event) => setSearch(event.target.value)}
      />
      <div className="menu-items" role="menu">
        {item(automaticLabel(detail.derivedProject), !detail.projectManual, () => onChoose(""), "")}
        {projects &&
          projectChoices(projects, search).map((project) =>
            item(
              project.name,
              detail.projectManual && nameKey(project.name) === nameKey(detail.project),
              () => onChoose(project.name),
            ),
          )}
        <button type="button" className="menu-item" role="menuitem" onClick={onNew}>
          <span className="menu-check" aria-hidden="true" />
          New project…
        </button>
      </div>
    </div>
  );
}
