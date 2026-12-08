// One session of the list (spec 02 sections 8.5 and 8.8). The row is not a
// link: a click opens the session, Cmd or Ctrl and a click another window, and
// a middle click does nothing.

import { type KeyboardEvent, type MouseEvent, useEffect, useRef, useState } from "react";
import { count, money, shortDateTime, tildePath } from "../../lib/formats.ts";
import { sessionPath } from "../../lib/router.ts";
import { displayName, subagentLabel, summaryNotes } from "../../lib/sessionFilters.ts";
import { AppInfo, type Row } from "../../mygo.ts";
import { errorText, isComposing, useApp } from "../context.ts";
import { askInsightRunning, generateInsight, useInsightRunning } from "../insightRuns.ts";
import { showToast } from "../Toasts.tsx";
import { SummaryPopover } from "./SummaryPopover.tsx";

const HOVER_MS = 450;

/** Renaming in place, held by the list. */
export interface Rename {
  /** The text of the input; null when not renaming. */
  draft: string | null;
  saving: boolean;
  start(): void;
  change(draft: string): void;
  save(): void;
  cancel(): void;
}

export function SessionRow({ row, rename }: { row: Row; rename: Rename }) {
  const { router, reloadSessions } = useApp();
  const running = useInsightRunning(row.file, "summary");
  const canSummarize = !row.hasSummary || row.summaryStale;
  const editing = rename.draft !== null;
  const path = sessionPath(row.file);

  // Which side of the row the popover is on; null when there is none.
  const [popover, setPopover] = useState<"above" | "below" | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout>>(undefined);
  useEffect(() => () => clearTimeout(timer.current), []);
  const hidePopover = () => {
    clearTimeout(timer.current);
    setPopover(null);
  };
  const showPopoverSoon = (element: Element) => {
    clearTimeout(timer.current);
    if (!row.hasSummary || editing) return;
    timer.current = setTimeout(
      () => setPopover(element.getBoundingClientRect().bottom > window.innerHeight / 2 ? "above" : "below"),
      HOVER_MS,
    );
  };

  const open = (event: MouseEvent | KeyboardEvent) => {
    if (path === null) return;
    if (event.metaKey || event.ctrlKey) AppInfo.openWindow(path).catch((error) => showToast(errorText(error)));
    else router.navigate(path);
  };

  const summarize = () => {
    hidePopover();
    generateInsight(row.file, "summary").then(
      () => reloadSessions().catch((error) => showToast(`Error: ${errorText(error)}`)),
      (error) => showToast(`Summarize failed: ${errorText(error)}`),
    );
  };

  const summarizeLabel = row.hasSummary ? "Update summary" : "Summarize this session";
  const notes = summaryNotes(row);

  return (
    <div
      className="session-row"
      tabIndex={0}
      onClick={(event) => {
        // What is clickable inside the row does its own thing, and a stray click
        // must not leave a name half typed.
        if (editing || (event.target as Element).closest("a, button, input, form, .summary-popover")) return;
        open(event);
      }}
      onKeyDown={(event) => {
        if (event.target === event.currentTarget && event.key === "Enter") open(event);
      }}
      onMouseEnter={() => {
        if (canSummarize) askInsightRunning(row.id, row.file, "summary");
      }}
    >
      <div className="session-main" onMouseEnter={(event) => showPopoverSoon(event.currentTarget)} onMouseLeave={hidePopover}>
        {rename.draft !== null ? (
          <form
            className="rename-form"
            onSubmit={(event) => {
              event.preventDefault();
              rename.save();
            }}
            onKeyDown={(event) => {
              // Enter and Esc belong to an input method while it composes.
              if (isComposing(event.nativeEvent)) {
                if (event.key === "Enter") event.preventDefault();
              } else if (event.key === "Escape") {
                event.preventDefault();
                if (!rename.saving) rename.cancel();
              }
            }}
          >
            <input
              className="text-input"
              aria-label="Session name"
              placeholder="Session name (empty to clear)"
              maxLength={200}
              autoComplete="off"
              autoFocus
              onFocus={(event) => event.currentTarget.select()}
              readOnly={rename.saving}
              value={rename.draft}
              onChange={(event) => rename.change(event.target.value)}
            />
            <button type="submit" className="button button-primary" disabled={rename.saving}>
              Save
            </button>
            <button type="button" className="button" disabled={rename.saving} onClick={rename.cancel}>
              Cancel
            </button>
          </form>
        ) : (
          <div className={row.name ? "session-title" : "session-title unnamed"}>{displayName(row)}</div>
        )}
        {row.cwd && <div className="session-cwd">{tildePath(row.cwd)}</div>}
        {row.hasSummary && (row.tldr || notes) && (
          <div className="session-summary">
            <span className="session-tldr">{row.tldr}</span>
            <span className="session-notes">{notes}</span>
          </div>
        )}
        {(row.project || row.tags.length > 0 || row.subagents > 0) && (
          <div className="chips">
            {row.project && <span className={row.projectDerived ? "chip chip-project derived" : "chip chip-project"}>{row.project}</span>}
            {row.tags.map((tag) => (
              <span key={tag} className="chip">
                #{tag}
              </span>
            ))}
            {row.subagents > 0 && <span className="chip">{subagentLabel(row.subagents)}</span>}
          </div>
        )}
        {popover && !editing && <SummaryPopover file={row.file} side={popover} onClose={hidePopover} />}
      </div>
      <div className="session-metrics">
        {row.model && <span>{row.model}</span>}
        <span>{count(row.msgs)} msgs</span>
        <span>{money(row.cost, row.unknownPrice)}</span>
        <span>started {row.started ? shortDateTime(row.started) : "—"}</span>
        <span>last active {row.lastActive ? shortDateTime(row.lastActive) : "—"}</span>
      </div>
      <div className="session-actions">
        {(canSummarize || running) && (
          <button
            type="button"
            className={running ? "icon-button busy" : "icon-button"}
            aria-label={summarizeLabel}
            title={summarizeLabel}
            disabled={running}
            onClick={summarize}
          >
            {running ? "…" : <span aria-hidden="true">✨</span>}
          </button>
        )}
        <button
          type="button"
          className="icon-button"
          aria-label="Rename"
          title="Rename"
          onClick={() => {
            hidePopover();
            rename.start();
          }}
        >
          <span aria-hidden="true">✎</span>
        </button>
      </div>
    </div>
  );
}
