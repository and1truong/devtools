// The conversation of a session (docs/plan/03-gap-decisions.md G5 item 5): its
// turns in order, with what lies between them. A sub-agent's conversation is
// laid out and drawn the same way.

import { useCallback, useEffect, useRef, useState } from "react";
import { compactLine, idleLabel, isClipped, type Item, layoutConversation } from "../../lib/conversation.ts";
import { type Source, sourceOfFile } from "../../lib/source.ts";
import { type Detail, type Entry, Sessions, type Turn as TurnTotals } from "../../mygo.ts";
import { Markdown } from "../Markdown.tsx";
import { SubagentBlock } from "./SubagentBlock.tsx";
import { Collapsible, MessageBlocks, MessageCard, ShowFull, Turn, useFull } from "./Turn.tsx";
import { type Page, type Pages, usePages } from "./usePages.ts";

/** Which transcript is shown, and how. */
export interface Scope {
  source: Source;
  file: string;
  /** "" for the session's own transcript. */
  agentId: string;
  /** 1 inside a sub-agent. */
  depth: number;
  showAll: boolean;
  /** On the page of one message, its id: how the whole of its text is asked for. */
  messageId?: string;
}

// Kept in memory only (G5): until the page is reloaded.
let showAllEvents = false;

/** A message of the conversation to go to; n tells one request from the next. */
export interface Jump {
  id: string;
  n: number;
}

export function Conversation({ detail, jump }: { detail: Detail; jump: Jump | null }) {
  const { file } = detail;
  const [showAll, setShowAll] = useState(showAllEvents);
  const source = sourceOfFile(file);
  const load = useCallback((from: number, count: number) => Sessions.entries(source, file, from, count), [source, file]);
  const pages = usePages(load, `${detail.size}:${detail.fileMod}`);
  const scope: Scope = { source, file, agentId: "", depth: 0, showAll };
  const section = useJump(jump, pages);

  return (
    <section className="conversation" aria-label="Conversation" ref={section}>
      <div className="conversation-head">
        <label>
          <input
            type="checkbox"
            checked={showAll}
            onChange={(event) => {
              showAllEvents = event.target.checked;
              setShowAll(showAllEvents);
            }}
          />{" "}
          Show all events
        </label>
      </div>
      <Transcript pages={pages} turns={detail.turns} scope={scope} />
      {detail.unlinked.length > 0 && (
        <>
          <h2 className="unlinked-title">Unlinked sub-agents</h2>
          {detail.unlinked.map((info) => (
            <SubagentBlock key={info.agentId} info={info} id={info.agentId} scope={scope} />
          ))}
        </>
      )}
    </section>
  );
}

// Brings the message of a jump into sight, loading the pages up to it first.
function useJump<P extends Page>(jump: Jump | null, pages: Pages<P>) {
  const section = useRef<HTMLElement>(null);
  const done = useRef(0);
  const { entries, reach } = pages;
  useEffect(() => {
    if (!jump || done.current === jump.n) return;
    // Only messages of the session's own transcript carry an id.
    const target = section.current?.querySelector(`[data-entry-id="${CSS.escape(jump.id)}"]`);
    if (!target) {
      reach((entry) => entry.id === jump.id);
      return;
    }
    done.current = jump.n;
    section.current?.querySelector(".jumped")?.classList.remove("jumped");
    target.classList.add("jumped");
    target.scrollIntoView({ block: "start" });
  }, [jump, entries, reach]);
  return section;
}

/** What is loaded of a transcript, and the way to the rest. */
export function Transcript<P extends Page>({ pages, turns, scope }: { pages: Pages<P>; turns: TurnTotals[]; scope: Scope }) {
  return (
    <>
      <Items items={layoutConversation(pages.entries, turns, scope.showAll)} scope={scope} />
      <More pages={pages} />
    </>
  );
}

// The next page is loaded as its place comes near.
function More<P extends Page>({ pages }: { pages: Pages<P> }) {
  const place = useRef<HTMLDivElement>(null);
  const { hasMore, loading, error, more } = pages;
  const loaded = pages.entries.length;
  useEffect(() => {
    if (!hasMore || loading || error || !place.current) return;
    // A new observer tells at once whether the place is in sight.
    const observer = new IntersectionObserver(
      (seen) => {
        if (seen.some((entry) => entry.isIntersecting)) more();
      },
      { rootMargin: "600px" },
    );
    observer.observe(place.current);
    return () => observer.disconnect();
  }, [hasMore, loading, error, loaded, more]);

  if (error !== null) {
    return (
      <p className="error" role="alert">
        Error: {error}{" "}
        <button type="button" className="button" onClick={more}>
          Retry
        </button>
      </p>
    );
  }
  if (loading && loaded === 0) return <p className="muted">Loading…</p>;
  if (!hasMore) return null;
  return (
    <div ref={place} className="load-more">
      <button type="button" className="button" disabled={loading} onClick={more}>
        {loading ? "Loading…" : "Load more"}
      </button>
    </div>
  );
}

export function Items({ items, scope }: { items: Item[]; scope: Scope }) {
  return items.map((item) => {
    switch (item.kind) {
      case "idle":
        return (
          <div key={item.key} className="divider idle">
            {idleLabel(item.ms)}
          </div>
        );
      case "turn":
        return <Turn key={item.key} turn={item.turn} done={item.done} items={item.items} scope={scope} />;
      case "entry":
        return item.compact ? (
          <CompactEntry key={item.key} entry={item.entry} scope={scope} />
        ) : (
          <EntryView key={item.key} entry={item.entry} scope={scope} />
        );
    }
  });
}

function EntryView({ entry, scope }: { entry: Entry; scope: Scope }) {
  if (entry.message) return <MessageCard entry={entry} message={entry.message} scope={scope} />;
  if (entry.modelChange) return <div className="model-change">Model → {entry.modelChange.to}</div>;
  if (entry.compaction) {
    return (
      <div className="compaction">
        <div className="divider">Context compacted</div>
        {(entry.compaction.summary || entry.truncated) && (
          <Collapsible label={entry.truncated ? "summary · clipped" : "summary"}>
            <EntryText entry={entry} scope={scope} text={entry.compaction.summary ?? ""} markdown />
          </Collapsible>
        )}
      </div>
    );
  }
  const notification = entry.notification;
  if (!notification) return null;
  const failed = notification.level === "error" || notification.kind === "api_error";
  return (
    <div className={failed ? "notice failed" : "notice"}>
      <div className="notice-kind">{notification.level ? `${notification.kind} · ${notification.level}` : notification.kind}</div>
      <EntryText entry={entry} scope={scope} text={notification.text ?? ""} />
    </div>
  );
}

// The text of a compaction or of a notification, all of it when asked for.
function EntryText({ entry, scope, text, markdown }: { entry: Entry; scope: Scope; text: string; markdown?: boolean }) {
  const full = useFull(() => Sessions.block(scope.source, scope.file, scope.agentId, entry.index, 0));
  const shown = full.value?.text ?? text;
  return (
    <>
      {markdown ? <Markdown source={shown} autolink /> : <div className="plain-text">{shown}</div>}
      {entry.truncated && !full.value && <ShowFull full={full} />}
    </>
  );
}

// What only "Show all events" shows: one grey line, which opens to the rest.
function CompactEntry({ entry, scope }: { entry: Entry; scope: Scope }) {
  const { message, notification } = entry;
  const clipped = entry.truncated || message?.omittedBlocks || message?.blocks.some(isClipped);
  const label = `${compactLine(entry)}${clipped ? " · clipped" : ""}`;
  if (!message && !notification?.text && !entry.truncated) return <div className="compact-event">{label}</div>;
  return (
    <div className="compact-event">
      <Collapsible label={label}>
        {message ? (
          <MessageBlocks entry={entry} message={message} scope={scope} plain />
        ) : (
          <EntryText entry={entry} scope={scope} text={notification?.text ?? ""} />
        )}
      </Collapsible>
    </div>
  );
}
