// The summary of a session (G5 item 4), which folds away and stays so.

import { useState } from "react";
import { shortDateTime } from "../../lib/formats.ts";
import { summaryParts } from "../../lib/sessionEdit.ts";
import { prefs } from "../../lib/storage.ts";
import { type Detail, type Insight, Insights } from "../../mygo.ts";
import { ClaudeButton } from "../ClaudeButton.tsx";
import { errorText } from "../context.ts";
import { summarize } from "../insightRuns.ts";
import { Markdown } from "../Markdown.tsx";
import { showToast } from "../Toasts.tsx";

export function SummaryBlock({
  detail,
  summary,
  running,
  reload,
}: {
  detail: Detail;
  summary: Insight | undefined;
  running: boolean;
  reload(): Promise<void>;
}) {
  const [collapsed, setCollapsed] = useState(() => prefs.summaryCollapsed.get());
  const toggle = () => {
    prefs.summaryCollapsed.set(!collapsed);
    setCollapsed(!collapsed);
  };

  // Being canceled is how the generation then ends: no toast for that.
  const cancel = () => {
    Insights.cancel(detail.id, "summary").catch((error) => showToast(`Error: ${errorText(error)}`));
  };

  const remove = async () => {
    try {
      await Insights.delete(detail.file, "summary");
    } catch (error) {
      showToast(`Delete failed: ${errorText(error)}`);
      return;
    }
    await reload();
  };

  const generate = (
    <>
      <ClaudeButton className="button" align="left" busy={running} onClick={() => summarize(detail.file)}>
        {running ? "Running…" : summary ? "Regenerate" : "Generate"}
      </ClaudeButton>
      {running && (
        <button type="button" className="button" onClick={cancel}>
          Cancel
        </button>
      )}
    </>
  );

  if (!summary) {
    return (
      <section className="summary-block" aria-label="Summary">
        <div className="summary-head">
          <span className="muted">No summary yet</span>
          {generate}
        </div>
      </section>
    );
  }
  const { tldr, rest } = summaryParts(summary.content);
  return (
    <section className="summary-block" aria-label="Summary">
      <div className="summary-head">
        <button type="button" className="disclosure summary-toggle" aria-expanded={!collapsed} onClick={toggle}>
          Summary
        </button>
        {detail.summaryStale && <span className="badge">outdated</span>}
        <span className="muted summary-source">
          {[summary.model, shortDateTime(summary.createdAt * 1000)].filter(Boolean).join(" · ")}
        </span>
        {generate}
        <button type="button" className="button" disabled={running} onClick={() => void remove()}>
          Delete
        </button>
      </div>
      {!collapsed && (
        <div className="summary-body">
          {tldr && (
            <div className="summary-lead">
              <Markdown source={tldr} />
            </div>
          )}
          <Markdown source={rest} />
        </div>
      )}
    </section>
  );
}
