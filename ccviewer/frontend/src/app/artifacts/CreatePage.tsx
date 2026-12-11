// The form that makes an artifact of a file, folder or zip (spec 09 lines 71 to
// 83). The page never reads the upload itself: it hands the app a path the app
// gave it, from its dialog or from a drop, and shows what Go says of it.

import { useEffect, useId, useRef, useState } from "react";
import { MAX_DESCRIPTION, MAX_TITLE, withDraft } from "../../lib/artifactEdit.ts";
import {
  autofill,
  createFailure,
  emptyTitle,
  type Failure,
  footerHint,
  importWarnings,
  inspectFailure,
} from "../../lib/createForm.ts";
import { createHeldChoice } from "../../lib/heldChoice.ts";
import { createLatest } from "../../lib/latest.ts";
import { artifactPath, artifactsPath } from "../../lib/router.ts";
import { formSlug } from "../../lib/slugForm.ts";
import { type ArtifactCreated, type ArtifactInspection, Artifacts } from "../../mygo.ts";
import { errorText, isComposing, useApp } from "../context.ts";
import { showToast } from "../Toasts.tsx";
import { TopBar } from "../TopBar.tsx";
import { artifactsChanged, takeDrop, useArtifactData } from "./data.ts";
import { DropZone, type PickMode, useFileDrop } from "./DropZone.tsx";
import { keepFocus, TagField } from "./EditDrawer.tsx";
import { PreviewPane } from "./PreviewPane.tsx";

/** How long after "Artifact created" the app's notes follow. */
const NOTES_AFTER_MS = 2400;

// Told that a choice is gone; called by the form's handlers, never while it mounts.
const releaseUpload = (paths: string[]) => Artifacts.release(paths);

interface Chosen {
  paths: string[];
  inspection: ArtifactInspection;
}

export function CreatePage() {
  const { router } = useApp();
  const [chosen, setChosen] = useState<Chosen | null>(null);
  const [reading, setReading] = useState(false);
  const [failure, setFailure] = useState<Failure | null>(null);
  const [warnings, setWarnings] = useState<string[]>([]);
  const [title, setTitle] = useState(emptyTitle);
  const [description, setDescription] = useState("");
  const [tags, setTags] = useState<string[]>([]);
  // What the tag input holds, which Create takes along.
  const [tagDraft, setTagDraft] = useState("");
  const [uploading, setUploading] = useState(false);
  // The upload under way, which also tells a drop that it comes too late.
  const upload = useRef<AbortController | null>(null);
  const [latest] = useState(createLatest);
  // The upload behind the choice, which the app is told of when it goes.
  const [held] = useState(() => createHeldChoice(releaseUpload));
  const mounted = useRef(true);
  const titleError = useId();
  const { data } = useArtifactData(Artifacts.list);

  const forget = () => {
    setChosen(null);
    setFailure(null);
    setWarnings([]);
    setTitle((now) => autofill(now, ""));
  };

  const choose = (paths: string[]) => {
    if (upload.current) return;
    const isLatest = latest.take();
    held.hold(paths);
    forget();
    setReading(true);
    Artifacts.inspect(paths).then(
      (inspection) => {
        if (!isLatest()) return;
        setReading(false);
        setChosen({ paths, inspection });
        setTitle((now) => autofill(now, inspection.title));
      },
      (error: unknown) => {
        if (!isLatest()) return;
        setReading(false);
        setFailure(inspectFailure(errorText(error), paths[0] ?? ""));
      },
    );
  };

  const dragging = useFileDrop(choose);

  // Leaving the form gives the choice up, unless a Create is under way (it
  // releases the upload itself once the artifact exists). Looked at after the
  // cleanup, as StrictMode unmounts and mounts a form at once.
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      setTimeout(() => {
        if (!mounted.current && !upload.current) held.drop();
      }, 0);
    };
  }, [held]);

  // What was dropped on the empty list.
  useEffect(() => {
    const paths = takeDrop();
    if (paths.length > 0) choose(paths);
  }, []);

  useEffect(() => {
    if (!chosen) return;
    let stopped = false;
    importWarnings(chosen.inspection).then(
      (found) => !stopped && setWarnings(found),
      (error: unknown) => !stopped && showToast(`Error: ${errorText(error)}`),
    );
    return () => {
      stopped = true;
    };
  }, [chosen]);

  const pick = (mode: PickMode) => {
    const onScreen = router.tokens.take();
    Artifacts.pickFiles(mode).then(
      // Nothing when the dialog is cancelled.
      (paths) => onScreen() && paths.length > 0 && choose(paths),
      (error: unknown) => showToast(`Error: ${errorText(error)}`),
    );
  };

  const clear = () => {
    latest.take();
    held.drop();
    forget();
  };

  const hint = footerHint(chosen !== null, title.text);

  const create = async () => {
    if (!chosen || hint || upload.current) return;
    const typed = withDraft(tags, tagDraft);
    // Never created without the tag that is typed.
    if (typed.error) {
      showToast(typed.error);
      return;
    }
    const abort = new AbortController();
    upload.current = abort;
    setUploading(true);
    setFailure(null);
    const onScreen = router.tokens.take();
    const slug = formSlug(title.text);
    let created: ArtifactCreated;
    try {
      created = await Artifacts.create.with({ signal: abort.signal })({
        paths: chosen.paths,
        ...(slug && { slug }),
        title: title.text.trim(),
        description,
        tags: typed.tags,
      });
    } catch (error) {
      upload.current = null;
      // The user cancelled: nothing to tell.
      if (abort.signal.aborted) return;
      // The form is gone: nobody will try again.
      if (!mounted.current) held.drop();
      // The form keeps what is chosen, to try again.
      setUploading(false);
      setFailure(createFailure(errorText(error)));
      if (!onScreen()) showToast(`Error: ${errorText(error)}`);
      return;
    }
    upload.current = null;
    held.settle();
    artifactsChanged();
    const path = artifactPath(created.artifact.id);
    // The user has gone elsewhere, and stays there.
    if (abort.signal.aborted || !onScreen() || path === null) {
      showToast("Artifact created");
      return;
    }
    router.navigate(path);
    showToast("Artifact created");
    if (created.notes.length > 0) {
      const stillThere = router.tokens.take();
      setTimeout(() => stillThere() && showToast(created.notes.join(" ")), NOTES_AFTER_MS);
    }
  };

  const missingTitle = title.edited && !title.text.trim();

  return (
    <>
      <TopBar crumbs={[{ label: "Artifacts", href: artifactsPath() }, { label: "New artifact" }]} />
      <form
        className="content create"
        onKeyDown={(event) => {
          // The Enter that ends a composition must not upload.
          if (event.key === "Enter" && isComposing(event.nativeEvent)) event.preventDefault();
        }}
        onSubmit={(event) => {
          event.preventDefault();
          void create();
        }}
      >
        <header className="art-header">
          <h1>New artifact</h1>
          <p className="muted">Upload a file, a folder or a zip, then give it a title, description and tags.</p>
        </header>
        <div className="create-columns">
          <div className="create-main">
            <DropZone
              dragging={dragging}
              reading={reading}
              chosen={chosen?.inspection ?? null}
              failure={failure}
              warnings={warnings}
              busy={uploading}
              onPick={pick}
              onClear={clear}
            />
            <label className="field">
              <span>Title</span>
              <input
                className="text-input"
                required
                maxLength={MAX_TITLE}
                autoComplete="off"
                aria-invalid={missingTitle}
                aria-describedby={missingTitle ? titleError : undefined}
                value={title.text}
                onChange={(event) => setTitle({ text: event.target.value, edited: true })}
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
                value={description}
                onChange={(event) => setDescription(event.target.value)}
              />
            </label>
            <TagField tags={tags} draft={tagDraft} existing={data?.tags ?? []} onChange={setTags} onDraft={setTagDraft} />
          </div>
          <PreviewPane chosen={chosen?.inspection ?? null} failed={failure !== null} title={title.text} />
        </div>
        <div className="create-foot">
          <span className="muted">{hint}</span>
          <button
            type="button"
            className="button"
            onClick={() => {
              upload.current?.abort();
              router.navigate(artifactsPath());
            }}
          >
            Cancel
          </button>
          <button type="submit" className="button button-primary" disabled={hint !== "" || uploading} onMouseDown={keepFocus}>
            {uploading ? "Uploading…" : "Create artifact"}
          </button>
        </div>
      </form>
    </>
  );
}
