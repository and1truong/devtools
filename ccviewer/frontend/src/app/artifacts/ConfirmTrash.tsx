// Moving an artifact to Trash, from a card or the viewer, and the way back
// (spec 09 line 67).

import { itemPath } from "../../lib/artifactFilters.ts";
import { tildePath } from "../../lib/formats.ts";
import { type Artifact, Artifacts } from "../../mygo.ts";
import { errorText } from "../context.ts";
import { confirmDialog } from "../Dialogs.tsx";
import { showToast } from "../Toasts.tsx";
import { artifactsChanged } from "./data.ts";

export const restoredMessage = (title: string): string => `Restored “${title}”`;

/** Brings an artifact back from Trash and says so. */
export async function restoreArtifact(id: string): Promise<void> {
  try {
    const restored = await Artifacts.restore(id);
    showToast(restoredMessage(restored.title));
  } catch (error) {
    showToast(errorText(error));
  }
  // Also after a failure: the state is not what this page thought.
  artifactsChanged();
}

/**
 * Asks, then moves the artifact to Trash. leave goes back to the list before
 * the toast shows, as a change of screen clears toasts.
 */
export async function moveToTrash(artifact: Artifact, itemsDir: string, leave?: () => void): Promise<void> {
  const ok = await confirmDialog({
    message: "Move this artifact to Trash?",
    detail: "It stays on disk and you can restore it from Trash at any time.",
    facts: [artifact.title, tildePath(itemPath(itemsDir, artifact.id))],
    confirmLabel: "Move to Trash",
    cancelIsDefault: true,
  });
  if (!ok) return;
  try {
    await Artifacts.trash(artifact.id);
  } catch (error) {
    showToast(errorText(error));
    artifactsChanged();
    return;
  }
  leave?.();
  artifactsChanged();
  showToast("Moved to Trash", { label: "Undo", run: () => void restoreArtifact(artifact.id) });
}
