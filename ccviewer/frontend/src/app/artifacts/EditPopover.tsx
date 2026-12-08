// The popover the viewer's Edit button opens: the fields of the drawer, with
// Save (spec 09 line 65).

import { type Artifact, type ArtifactList, Artifacts } from "../../mygo.ts";
import { useArtifactData } from "./data.ts";
import { EditError, EditFields, keepFocus, useEditForm } from "./EditDrawer.tsx";

export function EditPopover({
  artifact,
  start,
  onClose,
}: {
  /** As it was when the popover opened. */
  artifact: Artifact;
  /** The field that has the focus first. */
  start: "title" | "description";
  onClose(): void;
}) {
  // For the tags it may suggest.
  const { data } = useArtifactData<ArtifactList>(Artifacts.list);
  const edit = useEditForm(artifact, onClose, start);

  return (
    <div className="backdrop edit-popover-backdrop" onMouseDown={edit.onBackdrop}>
      <form
        className="edit-popover"
        role="dialog"
        aria-modal="true"
        aria-label="Edit details"
        tabIndex={-1}
        onKeyDown={edit.onKeyDown}
        onSubmit={edit.onSubmit}
      >
        <EditFields edit={edit} existing={data?.tags ?? []} />
        <EditError edit={edit} />
        <div className="dialog-buttons">
          <button type="button" className="button" disabled={edit.saving} onClick={edit.close}>
            Cancel
          </button>
          <button type="submit" className="button button-primary" disabled={!edit.canSave} onMouseDown={keepFocus}>
            {edit.saving ? "Saving…" : "Save"}
          </button>
        </div>
      </form>
    </div>
  );
}
