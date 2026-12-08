// The drawer that edits the title, description and tags of an artifact (spec 09
// line 65). The files of an artifact never change.

import { type KeyboardEvent, useEffect, useId, useRef, useState } from "react";
import {
  addTags,
  clipChars,
  createdTime,
  editPatch,
  fileSize,
  formOf,
  isDirty,
  MAX_DESCRIPTION,
  MAX_TAG,
  MAX_TITLE,
  tagSuggestions,
} from "../../lib/artifactEdit.ts";
import { wrapIndex } from "../../lib/keys.ts";
import { typedTags } from "../../lib/sessionEdit.ts";
import { type Artifact, type ArtifactTag, Artifacts } from "../../mygo.ts";
import { errorText, isComposing, trapTab, useApp, useOverlay } from "../context.ts";
import { showToast } from "../Toasts.tsx";
import { artifactsChanged } from "./data.ts";

export function EditDrawer({
  artifact,
  tags: existing,
  onClose,
}: {
  /** As it was when the drawer opened. */
  artifact: Artifact;
  /** The tags of all artifacts, for the suggestions. */
  tags: readonly ArtifactTag[];
  onClose(): void;
}) {
  const { router } = useApp();
  const [form, setForm] = useState(() => formOf(artifact));
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const title = useRef<HTMLInputElement>(null);
  const titleError = useId();

  const patch = editPatch(artifact, form);
  const dirty = isDirty(patch);
  const missingTitle = form.title.trim() === "";

  // A save under way is not left: its error would have nowhere to show.
  const close = () => {
    if (!saving) onClose();
  };
  useOverlay(close);

  useEffect(() => {
    const before = document.activeElement;
    title.current?.focus();
    return () => {
      if (before instanceof HTMLElement && before.isConnected) before.focus();
    };
  }, []);

  const save = async () => {
    if (saving || missingTitle || !dirty) return;
    const onScreen = router.tokens.take();
    setSaving(true);
    setError("");
    try {
      await Artifacts.update(artifact.id, patch);
    } catch (failure) {
      setError(errorText(failure));
      setSaving(false);
      return;
    }
    artifactsChanged();
    if (!onScreen()) return;
    onClose();
    showToast("Details saved");
  };

  return (
    <div
      className="backdrop drawer-backdrop"
      onMouseDown={(event) => {
        if (event.target !== event.currentTarget) return;
        // The focus stays in the drawer.
        event.preventDefault();
        if (dirty) showToast("Unsaved changes. Save or Cancel.");
        else close();
      }}
    >
      <form
        className="drawer"
        role="dialog"
        aria-modal="true"
        aria-label="Edit details"
        tabIndex={-1}
        onKeyDown={(event) => {
          // The Enter that ends a composition must not save.
          if (event.key === "Enter" && isComposing(event.nativeEvent)) event.preventDefault();
          trapTab(event);
        }}
        onSubmit={(event) => {
          event.preventDefault();
          void save();
        }}
      >
        <h2>Edit details</h2>
        <div className="drawer-body">
          <label className="field">
            <span>Title</span>
            <input
              ref={title}
              className="text-input"
              required
              maxLength={MAX_TITLE}
              autoComplete="off"
              aria-invalid={missingTitle}
              aria-describedby={missingTitle ? titleError : undefined}
              value={form.title}
              onChange={(event) => setForm({ ...form, title: event.target.value })}
            />
          </label>
          {missingTitle && (
            <p id={titleError} className="error field-error">
              A title is required.
            </p>
          )}
          <label className="field">
            <span>Description</span>
            <textarea
              className="text-input"
              rows={4}
              maxLength={MAX_DESCRIPTION}
              placeholder="What is this and why keep it?"
              value={form.description}
              onChange={(event) => setForm({ ...form, description: event.target.value })}
            />
          </label>
          <TagField tags={form.tags} existing={existing} onChange={(tags) => setForm((now) => ({ ...now, tags }))} />
          <dl className="facts">
            <dt>Folder</dt>
            <dd>
              <code>items/{artifact.id}/</code>
            </dd>
            <dt>File</dt>
            <dd>
              <code>{artifact.entry}</code> · {fileSize(artifact.size)}
            </dd>
            <dt>Created</dt>
            <dd>{createdTime(artifact.createdAt)}</dd>
          </dl>
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
        </div>
        <div className="drawer-foot">
          {dirty && <span className="muted">Unsaved changes</span>}
          <button type="button" className="button" disabled={saving} onClick={close}>
            Cancel
          </button>
          <button type="submit" className="button button-primary" disabled={saving || missingTitle || !dirty}>
            {saving ? "Saving…" : "Save changes"}
          </button>
        </div>
      </form>
    </div>
  );
}

/** The tags of the drawer, and of the create form. */
export function TagField({
  tags,
  existing,
  onChange,
}: {
  tags: string[];
  existing: readonly ArtifactTag[];
  onChange(tags: string[]): void;
}) {
  const [draft, setDraft] = useState("");
  // The suggestions show while something is typed, or after an arrow key.
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState(-1);
  const input = useRef<HTMLInputElement>(null);
  const list = useId();
  const suggestions = open ? tagSuggestions(existing, tags, draft) : [];

  const add = (typed: string[]) => {
    const next = addTags(tags, typed);
    if (next.full) showToast("At most 30 tags");
    onChange(next.tags);
  };
  const reset = (rest = "") => {
    setDraft(rest);
    setOpen(rest !== "");
    setAt(-1);
  };

  const onKeyDown = (event: KeyboardEvent<HTMLInputElement>) => {
    if (isComposing(event.nativeEvent)) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setOpen(true);
      const all = tagSuggestions(existing, tags, draft);
      const step = event.key === "ArrowDown" ? 1 : -1;
      setAt(at < 0 ? (step > 0 ? 0 : all.length - 1) : wrapIndex(at + step, all.length));
    } else if (event.key === "Enter") {
      // Never the form's: Enter here adds a tag.
      event.preventDefault();
      const chosen = suggestions[at];
      add([chosen ? chosen.tag : draft]);
      reset();
    } else if (event.key === "Backspace" && draft === "" && !event.repeat) {
      event.preventDefault();
      onChange(tags.slice(0, -1));
    } else if (event.key === "Escape" && suggestions.length > 0) {
      // The list closes first, the drawer at the next press.
      event.preventDefault();
      setOpen(false);
      setAt(-1);
    }
  };

  return (
    <div className="field">
      <span>Tags</span>
      <div className="tag-field">
        {tags.map((tag) => (
          <span key={tag} className="chip">
            {tag}
            <button
              type="button"
              className="chip-remove"
              aria-label={`Remove tag ${tag}`}
              title="Remove"
              onClick={() => {
                onChange(tags.filter((other) => other !== tag));
                input.current?.focus();
              }}
            >
              ×
            </button>
          </span>
        ))}
        <input
          ref={input}
          className="tag-field-input"
          aria-label="Add a tag"
          placeholder="Add a tag, press Enter"
          role="combobox"
          aria-expanded={suggestions.length > 0}
          aria-controls={list}
          aria-activedescendant={suggestions[at] ? `${list}-${at}` : undefined}
          autoComplete="off"
          spellCheck={false}
          value={draft}
          onChange={(event) => {
            const typed = typedTags(event.target.value);
            if (typed.add.length > 0) add(typed.add);
            // At most 40 characters, counted as the app counts them.
            reset(clipChars(typed.rest, MAX_TAG));
          }}
          onBlur={() => {
            setOpen(false);
            setAt(-1);
          }}
          onKeyDown={onKeyDown}
        />
      </div>
      <ul id={list} className="tag-suggestions" role="listbox" hidden={suggestions.length === 0}>
        {suggestions.map(({ tag, label }, i) => (
          <li
            key={label}
            id={`${list}-${i}`}
            role="option"
            aria-selected={i === at}
            // Keeps the focus in the input.
            onMouseDown={(event) => event.preventDefault()}
            onMouseMove={() => setAt(i)}
            onClick={() => {
              add([tag]);
              reset();
            }}
          >
            {label}
          </li>
        ))}
      </ul>
    </div>
  );
}
