// The artifacts in Trash (spec 09 line 69). They stay until the user deletes
// them for good: there is no automatic cleanup.

import { type MouseEvent, useRef } from "react";
import { cardDate } from "../../lib/artifactFilters.ts";
import { artifactsPath } from "../../lib/router.ts";
import { type Artifact, Artifacts } from "../../mygo.ts";
import { errorText } from "../context.ts";
import { confirmDialog } from "../Dialogs.tsx";
import { showToast } from "../Toasts.tsx";
import { TopBar } from "../TopBar.tsx";
import { restoreArtifact } from "./ConfirmTrash.tsx";
import { artifactsChanged, useArtifactData, useThumbnailURLs } from "./data.ts";
import { Thumbnail } from "./Thumbnail.tsx";

const none: Artifact[] = [];

export function TrashPage() {
  const { data, error } = useArtifactData(Artifacts.listTrash);
  const urls = useThumbnailURLs(data ?? none);
  // The artifacts a call is under way for.
  const busy = useRef(new Set<string>());

  const once = async (id: string, call: () => Promise<void>) => {
    if (busy.current.has(id)) return;
    busy.current.add(id);
    try {
      await call();
    } finally {
      busy.current.delete(id);
    }
  };

  const remove = async (artifact: Artifact) => {
    const ok = await confirmDialog({
      message: "Delete permanently?",
      detail: "This removes the folder and its files from disk. This cannot be undone.",
      confirmLabel: "Delete permanently",
      cancelIsDefault: true,
    });
    if (!ok) return;
    await once(artifact.id, async () => {
      try {
        await Artifacts.delete(artifact.id);
        showToast("Deleted permanently");
      } catch (failure) {
        showToast(errorText(failure));
      }
      artifactsChanged();
    });
  };

  return (
    <>
      <TopBar crumbs={[{ label: "Artifacts", href: artifactsPath() }, { label: "Trash" }]} />
      <div className="content">
        <header className="art-header">
          <h1>Trash {data && <span className="group-count">{data.length}</span>}</h1>
          <p className="muted">Deleted artifacts stay on disk until you delete them permanently. Restore brings one back as it was.</p>
        </header>
        {!data && error && (
          <p className="error" role="alert">
            Error: {error}
          </p>
        )}
        {!data && !error && <p className="muted">Loading…</p>}
        {data?.length === 0 && (
          <div className="art-empty">
            <h2>Trash is empty</h2>
            <p className="muted">Artifacts you delete wait here until you restore them or delete them permanently.</p>
            <a href={artifactsPath()}>Back to artifacts</a>
          </div>
        )}
        <div className="art-rows">
          {data?.map((artifact) => (
            <article key={artifact.id} className="art-card art-trashed">
              <Thumbnail artifact={artifact} url={urls[artifact.id]} />
              <div className="art-body">
                <div className="art-title">
                  <strong>{artifact.title}</strong>
                </div>
                <p className={artifact.description ? "art-description" : "art-description muted"}>
                  {artifact.description || "No description"}
                </p>
                {artifact.tags.length > 0 && (
                  <div className="chips">
                    {artifact.tags.map((tag) => (
                      <span key={tag} className="chip">
                        {tag}
                      </span>
                    ))}
                  </div>
                )}
                <div className="art-foot">
                  {artifact.deletedAt !== undefined && <span>Deleted {cardDate(artifact.deletedAt)}</span>}
                  <code className="art-id">{artifact.id}</code>
                </div>
              </div>
              <div className="art-actions">
                <button type="button" className="button" onClick={() => void once(artifact.id, () => restoreArtifact(artifact.id))}>
                  Restore
                </button>
                <button
                  type="button"
                  className="button button-danger"
                  onClick={(event: MouseEvent<HTMLButtonElement>) => {
                    // WebKit gives a clicked button no focus; the dialog returns it here.
                    event.currentTarget.focus();
                    void remove(artifact);
                  }}
                >
                  Delete permanently
                </button>
              </div>
            </article>
          ))}
        </div>
      </div>
    </>
  );
}
