// The drawer that edits the title, description and tags of an artifact (spec 09
// line 65), and the parts it shares with the viewer's popover (EditPopover.tsx)
// and the create form. The files of an artifact never change.

import { type FormEvent, type KeyboardEvent, type MouseEvent, useEffect, useId, useRef, useState } from "react";
import {
  addTags,
  clipChars,
  createdTime,
  fileSize,
  formOf,
  MAX_DESCRIPTION,
  MAX_TAG,
  MAX_TITLE,
  pendingEdit,
  tagSuggestions,
  TOO_MANY_TAGS,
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
  const edit = useEditForm(artifact, onClose);

  return (
    <div className="backdrop drawer-backdrop" onMouseDown={edit.onBackdrop}>
      <form
        className="drawer"
        role="dialog"
        aria-modal="true"
        aria-label="Edit details"
        tabIndex={-1}
        onKeyDown={edit.onKeyDown}
        onSubmit={edit.onSubmit}
      >
        <h2>Edit details</h2>
        <div className="drawer-body">
          <EditFields edit={edit} existing={existing} />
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
          <EditError edit={edit} />
        </div>
        <div className="drawer-foot">
          {edit.dirty && <span className="muted">Unsaved changes</span>}
          <button type="button" className="button" disabled={edit.saving} onClick={edit.close}>
            Cancel
          </button>
          <button type="submit" className="button button-primary" disabled={!edit.canSave} onMouseDown={keepFocus}>
            {edit.saving ? "Saving…" : "Save changes"}
          </button>
        </div>
      </form>
    </div>
  );
}

/**
 * For the button that saves a form with a TagField. A click on it would take the
 * focus from the tag input, whose list of suggestions then closes and moves the
 * button from under the pointer before the click is made.
 */
export const keepFocus = (event: MouseEvent) => event.preventDefault();

/**
 * What the drawer and the popover of the viewer do alike: the form, saving, Esc,
 * the backdrop, and where the focus goes.
 */
export function useEditForm(artifact: Artifact, onClose: () => void, start: "title" | "description" = "title") {
  const { router } = useApp();
  const [form, setForm] = useState(() => formOf(artifact));
  // What the tag input holds, which a save takes along.
  const [tagDraft, setTagDraft] = useState("");
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState("");
  const title = useRef<HTMLInputElement>(null);
  const description = useRef<HTMLTextAreaElement>(null);

  const { patch, tagError, dirty } = pendingEdit(artifact, form, tagDraft);
  const missingTitle = form.title.trim() === "";
  const canSave = !saving && !missingTitle && dirty;

  // A save under way is not left: its error would have nowhere to show.
  const close = () => {
    if (!saving) onClose();
  };
  // Esc and a click on the backdrop never discard: with unsaved changes they
  // say so, and only Cancel or Save end the form.
  const leave = () => {
    if (dirty) showToast("Unsaved changes. Save or Cancel.");
    else close();
  };
  useOverlay(leave);

  useEffect(() => {
    const before = document.activeElement;
    (start === "title" ? title : description).current?.focus();
    return () => {
      if (before instanceof HTMLElement && before.isConnected) before.focus();
    };
  }, []);

  const save = async () => {
    if (!canSave) return;
    // Never saved without the tag that is typed.
    if (tagError) {
      showToast(tagError);
      return;
    }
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

  return {
    form,
    setForm,
    tagDraft,
    setTagDraft,
    saving,
    error,
    dirty,
    missingTitle,
    canSave,
    title,
    description,
    close,
    onBackdrop(event: MouseEvent) {
      if (event.target !== event.currentTarget) return;
      // The focus stays in the form.
      event.preventDefault();
      leave();
    },
    onKeyDown(event: KeyboardEvent<HTMLElement>) {
      // The Enter that ends a composition must not save.
      if (event.key === "Enter" && isComposing(event.nativeEvent)) event.preventDefault();
      trapTab(event);
    },
    onSubmit(event: FormEvent) {
      event.preventDefault();
      void save();
    },
  };
}

type Edit = ReturnType<typeof useEditForm>;

/** The title, description and tags. */
export function EditFields({ edit, existing }: { edit: Edit; existing: readonly ArtifactTag[] }) {
  const { form, setForm, missingTitle } = edit;
  const titleError = useId();
  return (
    <>
      <label className="field">
        <span>Title</span>
        <input
          ref={edit.title}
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
          ref={edit.description}
          className="text-input"
          rows={4}
          maxLength={MAX_DESCRIPTION}
          placeholder="What is this and why keep it?"
          value={form.description}
          onChange={(event) => setForm({ ...form, description: event.target.value })}
        />
      </label>
      <TagField
        tags={form.tags}
        draft={edit.tagDraft}
        existing={existing}
        onChange={(tags) => setForm((now) => ({ ...now, tags }))}
        onDraft={edit.setTagDraft}
      />
    </>
  );
}

export function EditError({ edit }: { edit: Edit }) {
  return edit.error ? (
    <p className="error" role="alert">
      {edit.error}
    </p>
  ) : null;
}

/**
 * The tags of the drawer, and of the create form. The form holds what is typed
 * too: it saves it with the tags (withDraft).
 */
export function TagField({
  tags,
  draft,
  existing,
  onChange,
  onDraft,
}: {
  tags: string[];
  /** What the input holds, not yet one of the tags. */
  draft: string;
  existing: readonly ArtifactTag[];
  onChange(tags: string[]): void;
  onDraft(draft: string): void;
}) {
  // The suggestions show while something is typed, or after an arrow key.
  const [open, setOpen] = useState(false);
  const [at, setAt] = useState(-1);
  const input = useRef<HTMLInputElement>(null);
  const list = useId();
  const suggestions = open ? tagSuggestions(existing, tags, draft) : [];

  const add = (typed: string[]) => {
    const next = addTags(tags, typed);
    if (next.full) showToast(TOO_MANY_TAGS);
    onChange(next.tags);
  };
  const reset = (rest = "") => {
    onDraft(rest);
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
