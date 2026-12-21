// The session screen (docs/plan/03-gap-decisions.md G5): top bar, header,
// summary and conversation, with the right panel and its rail (spec 02b section
// 9).
//
// What it shows is read again whenever the list of sessions is: when the window
// gets the focus, when an insight has been made, and after every change made
// here, which asks for the list again.

import { useEffect, useRef, useState } from "react";
import { createLatest } from "../../lib/latest.ts";
import { sessionsPath } from "../../lib/router.ts";
import type { Source } from "../../lib/source.ts";
import { displayName } from "../../lib/sessionFilters.ts";
import {
  eventsPreview,
  eventsStatus,
  insightsPreview,
  insightsStatus,
  modelsPreview,
  overviewPreview,
  overviewStatus,
  panelKinds,
  toolsPreview,
  userMessagesPreview,
} from "../../lib/sessionPanel.ts";
import { type Detail, type Insight, Insights, Sessions } from "../../mygo.ts";
import { ClaudeButton } from "../ClaudeButton.tsx";
import { errorText, useApp } from "../context.ts";
import { confirmDialog } from "../Dialogs.tsx";
import { askInsightRunning, summarize, useInsightRunning, useRunningKinds } from "../insightRuns.ts";
import type { RailSection } from "../SectionRail.tsx";
import { showToast } from "../Toasts.tsx";
import { TopBar } from "../TopBar.tsx";
import { Conversation, type Jump } from "./Conversation.tsx";
import { EventsSection } from "./EventsSection.tsx";
import { Header } from "./Header.tsx";
import { InsightsSection } from "./InsightsSection.tsx";
import { InThisSession } from "./InThisSession.tsx";
import { ModelsSection } from "./ModelsSection.tsx";
import { OverviewSection } from "./OverviewSection.tsx";
import { type PanelSection, RightPanel, usePanel } from "./RightPanel.tsx";
import { SuggestionCard } from "./SuggestionCard.tsx";
import { SummaryBlock } from "./SummaryBlock.tsx";
import { ToolsSection } from "./ToolsSection.tsx";

// Gap G5: the order of the rail.
const SESSION_SECTIONS: RailSection[] = [
  { id: "insights", icon: "✨", label: "Insights" },
  { id: "overview", icon: "📊", label: "Overview" },
  { id: "tools", icon: "🛠", label: "Tools" },
  { id: "models", icon: "🧮", label: "Models & tokens" },
  { id: "in-session", icon: "💬", label: "In this session" },
  { id: "events", icon: "🔔", label: "Events" },
];

const SECTION_IDS = SESSION_SECTIONS.map((section) => section.id);

interface Loaded {
  detail: Detail;
  /** The insights made, the summary among them, and the kinds there are. */
  insights: Insight[];
  kinds: string[];
}

export function SessionPage({ source, file }: { source: Source; file: string }) {
  const { router, sessions, reloadSessions } = useApp();
  const [loaded, setLoaded] = useState<Loaded | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [latest] = useState(createLatest);
  /** Whether a session is on the page now. */
  const shown = useRef(false);
  shown.current = loaded !== null;
  useEffect(() => {
    const isLatest = latest.take();
    Promise.all([Sessions.detail(source, file), Insights.get(source, file)]).then(
      ([detail, { insights, kinds }]) => {
        if (!isLatest()) return;
        setLoaded({ detail, insights, kinds });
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
  }, [source, file, sessions, latest]);

  const detail = loaded?.detail;
  const insights = loaded?.insights ?? [];
  const summary = insights.find((insight) => insight.kind === "summary");
  const kinds = panelKinds(loaded?.kinds ?? []);
  const running = useInsightRunning(file, "summary");
  const runningKinds = useRunningKinds(file, kinds);
  // A generation may have been started before this page was open.
  const id = detail?.id;
  const allKinds = loaded?.kinds.join(" ");
  useEffect(() => {
    if (id === undefined || !allKinds) return;
    for (const kind of allKinds.split(" ")) askInsightRunning(id, file, kind);
  }, [id, file, allKinds]);

  // Spec 02b line 55: Overview, or Insights when there are learnings.
  const learned = insights.some((insight) => insight.kind === "learnings");
  const panel = usePanel(SECTION_IDS, loaded ? [learned ? "insights" : "overview"] : null);
  const [jump, setJump] = useState<Jump | null>(null);
  const openMessage = (messageId: string) => setJump((was) => ({ id: messageId, n: (was?.n ?? 0) + 1 }));

  const [renaming, setRenaming] = useState(false);
  /** Reads the list, and with it this page, again after a change. */
  const reload = () => reloadSessions().catch((error) => showToast(`Error: ${errorText(error)}`));

  const trash = async () => {
    const onScreen = router.tokens.take();
    const hide = source === "devin";
    const ok = await confirmDialog({
      message: hide ? "Hide this session from the Devin CLI?" : "Move this session to the Trash?",
      confirmLabel: hide ? "Hide" : "Move to Trash",
      cancelIsDefault: true,
    });
    if (!ok) return;
    try {
      await Sessions.trash(source, file);
    } catch (error) {
      showToast(`${hide ? "Hide" : "Move to Trash"} failed: ${errorText(error)}`);
      return;
    }
    // Away first: the page would otherwise find its file gone, and a change of
    // screen takes the toast with it.
    if (onScreen()) router.navigate(sessionsPath(source));
    showToast(hide ? "Hidden" : "Moved to Trash");
    await reload();
  };

  const sections = (detail: Detail): PanelSection[] => {
    const { stats, userMessages } = detail;
    const parts: Record<string, Omit<PanelSection, keyof RailSection>> = {
      insights: {
        status: insightsStatus(kinds, insights, runningKinds, detail),
        preview: insightsPreview(kinds, insights, runningKinds),
        content: () => (
          <InsightsSection detail={detail} kinds={kinds} insights={insights} running={runningKinds} reload={reload} />
        ),
      },
      overview: {
        status: overviewStatus(detail),
        preview: overviewPreview(detail),
        content: () => <OverviewSection detail={detail} />,
      },
      tools: { status: "ok", preview: toolsPreview(stats), content: () => <ToolsSection stats={stats} /> },
      models: { status: "ok", preview: modelsPreview(stats), content: () => <ModelsSection stats={stats} /> },
      "in-session": {
        status: "ok",
        preview: userMessagesPreview(userMessages.length),
        content: () => <InThisSession file={file} messages={userMessages} onOpen={openMessage} />,
      },
      events: {
        status: eventsStatus(stats),
        preview: eventsPreview(stats.events),
        content: () => <EventsSection events={stats.events} />,
      },
    };
    return SESSION_SECTIONS.map((section) => ({ ...section, ...parts[section.id]! }));
  };

  const listed = sessions.sessions.find((row) => row.file === file);
  const name = detail ? displayName(detail) : listed ? displayName(listed) : file;
  const summarizeLabel = detail?.hasSummary ? "Update summary" : "Summarize";

  return (
    <>
      <TopBar
        crumbs={[{ label: "Sessions", href: sessionsPath(source) }, { label: name }]}
        source={source}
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
              <button
                type="button"
                className="icon-button"
                aria-label={source === "devin" ? "Hide session" : "Move to Trash"}
                title={source === "devin" ? "Hide session" : "Move to Trash"}
                onClick={() => void trash()}
              >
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
              <SummaryBlock detail={loaded.detail} summary={summary} running={running} reload={reload} />
              {summary?.suggest && !summary.suggestState && (
                <SuggestionCard key={summary.createdAt} file={file} suggestion={summary.suggest} reload={reload} />
              )}
              <Conversation detail={loaded.detail} jump={jump} />
            </>
          ) : failure === null ? (
            <p className="muted">Loading…</p>
          ) : (
            <p className="error" role="alert">
              {failure === "not found" ? "Session not found" : `Error: ${failure}`}
            </p>
          )}
        </div>
        <RightPanel panel={panel} rail={SESSION_SECTIONS} sections={detail ? sections(detail) : null} />
      </div>
    </>
  );
}
