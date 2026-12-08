// The session screen (docs/plan/03-gap-decisions.md G5): top bar, header,
// summary and conversation, with the section rail on the right.
//
// What it shows is read again whenever the list of sessions is: when the window
// gets the focus, when an insight has been made, and after every change made
// here, which asks for the list again.

import { useEffect, useRef, useState } from "react";
import { createLatest } from "../../lib/latest.ts";
import { sessionsPath } from "../../lib/router.ts";
import { displayName } from "../../lib/sessionFilters.ts";
import { type Detail, type Insight, Insights, Sessions } from "../../mygo.ts";
import { ClaudeButton } from "../ClaudeButton.tsx";
import { errorText, useApp, useScreenKeys } from "../context.ts";
import { confirmDialog } from "../Dialogs.tsx";
import { askInsightRunning, summarize, useInsightRunning } from "../insightRuns.ts";
import { type RailSection, SectionRail } from "../SectionRail.tsx";
import { showToast } from "../Toasts.tsx";
import { TopBar } from "../TopBar.tsx";
import { Conversation } from "./Conversation.tsx";
import { Header } from "./Header.tsx";
import { SuggestionCard } from "./SuggestionCard.tsx";
import { SummaryBlock } from "./SummaryBlock.tsx";

// Gap G5: the order of the rail.
export const SESSION_SECTIONS: RailSection[] = [
  { id: "insights", icon: "✨", label: "Insights" },
  { id: "overview", icon: "📊", label: "Overview" },
  { id: "tools", icon: "🛠", label: "Tools" },
  { id: "models", icon: "🧮", label: "Models & tokens" },
  { id: "in-session", icon: "💬", label: "In this session" },
  { id: "events", icon: "🔔", label: "Events" },
];

interface Loaded {
  detail: Detail;
  /** The summary, if one has been made. */
  summary: Insight | undefined;
}

export function SessionPage({ file }: { file: string }) {
  const { router, sessions, reloadSessions } = useApp();
  const [section, setSection] = useState<string | null>(null);
  useScreenKeys({
    section: (number) => setSection(SESSION_SECTIONS[number - 1]?.id ?? section),
    closePanel: () => setSection(null),
  });

  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [latest] = useState(createLatest);
  /** Whether a session is on the page now. */
  const shown = useRef(false);
  shown.current = loaded !== null;
  useEffect(() => {
    const isLatest = latest.take();
    Promise.all([Sessions.detail(file), Insights.get(file)]).then(
      ([detail, { insights }]) => {
        if (!isLatest()) return;
        setLoaded({ detail, summary: insights.find((insight) => insight.kind === "summary") });
        setFailure(null);
      },
      (error) => {
        if (!isLatest()) return;
        const message = errorText(error);
        setFailure(message);
        // What is shown stays, unless the file is gone.
        if (message === "not found") setLoaded(null);
        else if (shown.current) showToast(`Error: ${message}`);
      },
    );
  }, [file, sessions, latest]);

  const detail = loaded?.detail;
  const running = useInsightRunning(file, "summary");
  // A summary may have been started before this page was open.
  const id = detail?.id;
  useEffect(() => {
    if (id !== undefined) askInsightRunning(id, file, "summary");
  }, [id, file]);

  const [renaming, setRenaming] = useState(false);
  /** Reads the list, and with it this page, again after a change. */
  const reload = () => reloadSessions().catch((error) => showToast(`Error: ${errorText(error)}`));

  const trash = async () => {
    const onScreen = router.tokens.take();
    const ok = await confirmDialog({
      message: "Move this session to the Trash?",
      confirmLabel: "Move to Trash",
      cancelIsDefault: true,
    });
    if (!ok) return;
    try {
      await Sessions.trash(file);
    } catch (error) {
      showToast(`Move to Trash failed: ${errorText(error)}`);
      return;
    }
    // Away first: the page would otherwise find its file gone, and a change of
    // screen takes the toast with it.
    if (onScreen()) router.navigate(sessionsPath());
    showToast("Moved to Trash");
    await reload();
  };

  const listed = sessions.sessions.find((row) => row.file === file);
  const name = detail ? displayName(detail) : listed ? displayName(listed) : file;
  const summarizeLabel = detail?.hasSummary ? "Update summary" : "Summarize";

  return (
    <>
      <TopBar
        crumbs={[{ label: "Sessions", href: sessionsPath() }, { label: name }]}
        actions={
          detail && (
            <>
              <button
                type="button"
                className="icon-button"
                aria-label="Rename"
                title="Rename"
                onClick={() => {
                  setRenaming(true);
                  window.scrollTo(0, 0);
                }}
              >
                <span aria-hidden="true">✎</span>
              </button>
              <ClaudeButton
                className={running ? "icon-button busy" : "icon-button"}
                label={summarizeLabel}
                title={summarizeLabel}
                busy={running}
                onClick={() => summarize(file)}
              >
                {running ? "…" : <span aria-hidden="true">✨</span>}
              </ClaudeButton>
              <button type="button" className="icon-button" aria-label="Move to Trash" title="Move to Trash" onClick={() => void trash()}>
                <span aria-hidden="true">🗑</span>
              </button>
            </>
          )
        }
      />
      <div className="with-rail">
        <div className="content session-page">
          {loaded ? (
            <>
              <Header detail={loaded.detail} renaming={renaming} onRenamed={() => setRenaming(false)} reload={reload} />
              <SummaryBlock detail={loaded.detail} summary={loaded.summary} running={running} reload={reload} />
              {loaded.summary?.suggest && !loaded.summary.suggestState && (
                <SuggestionCard
                  key={loaded.summary.createdAt}
                  file={file}
                  suggestion={loaded.summary.suggest}
                  reload={reload}
                />
              )}
              <Conversation detail={loaded.detail} />
            </>
          ) : failure === null ? (
            <p className="muted">Loading…</p>
          ) : (
            <p className="error" role="alert">
              {failure === "not found" ? "Session not found" : `Error: ${failure}`}
            </p>
          )}
        </div>
        <SectionRail sections={SESSION_SECTIONS} active={section} onSelect={setSection} />
      </div>
    </>
  );
}
