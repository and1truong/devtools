// What a summary suggests for the session, to take as it is, change or drop
// (G5 item 4).

import { useState } from "react";
import { splitTags } from "../../lib/sessionEdit.ts";
import { sourceOfFile } from "../../lib/source.ts";
import { Insights, type Suggestion } from "../../mygo.ts";
import { errorText } from "../context.ts";
import { showToast } from "../Toasts.tsx";
import { MAX_NAME } from "./ProjectMenu.tsx";

export function SuggestionCard({
  file,
  suggestion,
  reload,
}: {
  file: string;
  suggestion: Suggestion;
  reload(): Promise<void>;
}) {
  const [title, setTitle] = useState(suggestion.title ?? "");
  const [project, setProject] = useState(suggestion.project ?? "");
  const [tags, setTags] = useState((suggestion.tags ?? []).join(", "));
  const [working, setWorking] = useState(false);
  // Only known of the project suggested, not of what is typed instead.
  const isNew = suggestion.projectKnown === false && project !== "" && project === suggestion.project;

  // The buttons stay off after success: the reload takes the card away.
  const act = async (failed: string, call: () => Promise<unknown>) => {
    setWorking(true);
    try {
      await call();
    } catch (error) {
      showToast(`${failed}: ${errorText(error)}`);
      setWorking(false);
      return;
    }
    await reload();
  };

  // A field left empty changes nothing; tags are added to those there are.
  const apply = () =>
    act("Apply failed", () =>
      Insights.applySuggestion(sourceOfFile(file), { file, title: title.trim(), project: project.trim(), tags: splitTags(tags) }),
    );
  const dismiss = () => act("Dismiss failed", () => Insights.dismissSuggestion(sourceOfFile(file), file));

  return (
    <form
      className="suggestion-card"
      aria-label="Suggestion"
      onSubmit={(event) => {
        event.preventDefault();
        void apply();
      }}
    >
      <h2>Suggestion</h2>
      <label>
        <span>Title</span>
        <input className="text-input" maxLength={200} autoComplete="off" value={title} onChange={(e) => setTitle(e.target.value)} />
      </label>
      <label>
        <span>Project</span>
        <input
          className="text-input"
          maxLength={MAX_NAME}
          autoComplete="off"
          value={project}
          onChange={(e) => setProject(e.target.value)}
        />
        {isNew && <span className="badge">new project</span>}
      </label>
      <label>
        <span>Tags</span>
        <input className="text-input" autoComplete="off" value={tags} onChange={(e) => setTags(e.target.value)} />
      </label>
      {suggestion.reason && <p className="muted">{suggestion.reason}</p>}
      <div className="suggestion-buttons">
        <button type="submit" className="button button-primary" disabled={working}>
          Apply
        </button>
        <button type="button" className="button" disabled={working} onClick={() => void dismiss()}>
          Dismiss
        </button>
      </div>
    </form>
  );
}
