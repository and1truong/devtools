// The name of a session, where it ran and when, and its tags and project
// (docs/plan/03-gap-decisions.md G5 items 2 and 3).

import { useState } from "react";
import { shortDateTime, tildePath } from "../../lib/formats.ts";
import { displayName } from "../../lib/sessionFilters.ts";
import { sourceOfFile } from "../../lib/source.ts";
import { type Detail, Sessions } from "../../mygo.ts";
import { errorText, isComposing } from "../context.ts";
import { showToast } from "../Toasts.tsx";
import { ProjectMenu } from "./ProjectMenu.tsx";
import { TagChips } from "./TagChips.tsx";

export function Header({
  detail,
  renaming,
  onRenamed,
  reload,
}: {
  detail: Detail;
  renaming: boolean;
  /** Renaming is over, saved or not. */
  onRenamed(): void;
  reload(): Promise<void>;
}) {
  const about = [
    detail.cwd && tildePath(detail.cwd),
    detail.branch,
    detail.started ? `started ${shortDateTime(detail.started)}` : "",
    detail.lastActive ? `last active ${shortDateTime(detail.lastActive)}` : "",
  ];
  return (
    <header className="session-header">
      {renaming ? (
        <RenameForm detail={detail} onDone={onRenamed} reload={reload} />
      ) : (
        <h1 className={detail.name ? undefined : "unnamed"}>{displayName(detail)}</h1>
      )}
      <p className="session-about">{about.filter(Boolean).join(" · ")}</p>
      <div className="chips session-chips">
        <TagChips detail={detail} reload={reload} />
        <ProjectMenu detail={detail} reload={reload} />
      </div>
    </header>
  );
}

function RenameForm({ detail, onDone, reload }: { detail: Detail; onDone(): void; reload(): Promise<void> }) {
  const [draft, setDraft] = useState(detail.name);
  const [saving, setSaving] = useState(false);

  const save = async () => {
    if (saving) return;
    const name = draft.trim();
    if (name === detail.name) return onDone();
    setSaving(true);
    try {
      await Sessions.rename(sourceOfFile(detail.file), detail.id, name);
    } catch (error) {
      showToast(`Rename failed: ${errorText(error)}`);
      setSaving(false);
      return;
    }
    await reload();
    onDone();
  };

  return (
    <form
      className="rename-form"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
      onKeyDown={(event) => {
        // Enter and Esc belong to an input method while it composes.
        if (isComposing(event.nativeEvent)) {
          if (event.key === "Enter") event.preventDefault();
        } else if (event.key === "Escape") {
          event.preventDefault();
          if (!saving) onDone();
        }
      }}
    >
      <input
        className="text-input"
        aria-label="Session name"
        placeholder="Session name (empty to clear)"
        maxLength={200}
        autoComplete="off"
        autoFocus
        onFocus={(event) => event.currentTarget.select()}
        readOnly={saving}
        value={draft}
        onChange={(event) => setDraft(event.target.value)}
      />
      <button type="submit" className="button button-primary" disabled={saving}>
        Save
      </button>
      <button type="button" className="button" disabled={saving} onClick={onDone}>
        Cancel
      </button>
    </form>
  );
}
