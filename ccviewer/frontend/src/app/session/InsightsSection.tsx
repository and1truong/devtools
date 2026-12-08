// The insights of a session other than its summary, which has a block of its own
// (spec 02b section 9.2, 03 section 9).

import { shortDateTime } from "../../lib/formats.ts";
import { isStale } from "../../lib/sessionPanel.ts";
import { type Detail, type Insight, Insights } from "../../mygo.ts";
import { ClaudeButton } from "../ClaudeButton.tsx";
import { errorText } from "../context.ts";
import { generate } from "../insightRuns.ts";
import { Markdown } from "../Markdown.tsx";
import { showToast } from "../Toasts.tsx";

export function InsightsSection({
  detail,
  kinds,
  insights,
  running,
  reload,
}: {
  detail: Detail;
  kinds: readonly string[];
  insights: readonly Insight[];
  running: readonly string[];
  reload(): Promise<void>;
}) {
  return kinds.map((kind) => (
    <InsightBlock
      key={kind}
      detail={detail}
      kind={kind}
      insight={insights.find((insight) => insight.kind === kind)}
      running={running.includes(kind)}
      reload={reload}
    />
  ));
}

function InsightBlock({
  detail,
  kind,
  insight,
  running,
  reload,
}: {
  detail: Detail;
  kind: string;
  insight: Insight | undefined;
  running: boolean;
  reload(): Promise<void>;
}) {
  // Being canceled is how the generation then ends: no toast for that.
  const cancel = () => {
    Insights.cancel(detail.id, kind).catch((error) => showToast(`Error: ${errorText(error)}`));
  };

  const remove = async () => {
    try {
      await Insights.delete(detail.file, kind);
    } catch (error) {
      showToast(`Delete failed: ${errorText(error)}`);
      return;
    }
    await reload();
  };

  return (
    <div className="insight">
      <div className="insight-head">
        <span className="insight-kind">{kind}</span>
        <ClaudeButton className="button" busy={running} onClick={() => generate(detail.file, kind)}>
          {running ? "Running…" : insight ? "Regenerate" : "Generate"}
        </ClaudeButton>
        <button
          type="button"
          className="icon-button"
          aria-label="Delete"
          title="Delete"
          disabled={!insight || running}
          onClick={() => void remove()}
        >
          ×
        </button>
      </div>
      {running && (
        <div className="insight-running">
          <span className="muted">Running…</span>
          <button type="button" className="button" onClick={cancel}>
            Cancel
          </button>
        </div>
      )}
      {insight && (
        <>
          <div className="insight-source">
            {isStale(insight, detail) && <span className="badge">outdated</span>}
            <span className="muted">
              {[shortDateTime(insight.createdAt * 1000), insight.model].filter(Boolean).join(" · ")}
            </span>
          </div>
          <div className="insight-body">
            <Markdown source={insight.content} />
          </div>
        </>
      )}
      <p className="insight-note">
        Generate sends this conversation (text, clipped tool output) to the model through Claude Code.
      </p>
    </div>
  );
}
