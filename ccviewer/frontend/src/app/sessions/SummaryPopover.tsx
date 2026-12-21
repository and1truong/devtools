// The whole summary of a session, loaded when the pointer rests on its row
// (spec 02 section 8.8).

import { useEffect, useState } from "react";
import { sourceOfFile } from "../../lib/source.ts";
import { Insights } from "../../mygo.ts";
import { errorText, useScreenKeys } from "../context.ts";
import { Markdown } from "../Markdown.tsx";

export function SummaryPopover({ file, side, onClose }: { file: string; side: "above" | "below"; onClose(): void }) {
  const [summary, setSummary] = useState<{ content: string } | { error: string } | null>(null);
  // Esc closes it. It is not among the overlays, which take the keys: it comes
  // up from the pointer alone, and "/" must go on working then.
  useScreenKeys({ closePanel: onClose });

  useEffect(() => {
    let stopped = false;
    Insights.get(sourceOfFile(file), file).then(
      ({ insights }) => !stopped && setSummary({ content: insights.find((i) => i.kind === "summary")?.content ?? "" }),
      (error) => !stopped && setSummary({ error: errorText(error) }),
    );
    return () => {
      stopped = true;
    };
  }, [file]);

  return (
    <div className={`summary-popover ${side}`} role="tooltip">
      {summary === null ? (
        <p className="muted">Loading…</p>
      ) : "error" in summary ? (
        <p className="error">Error: {summary.error}</p>
      ) : (
        <Markdown source={summary.content} />
      )}
    </div>
  );
}
