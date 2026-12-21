// The page of one message (spec 02b section 10), without "Save as prompt" and
// "Copy link" (decisions B and C5).

import { useEffect, useRef, useState } from "react";
import { clockTime } from "../../lib/formats.ts";
import { createLatest } from "../../lib/latest.ts";
import {
  costText,
  currentTurn,
  infoParts,
  messageTitle,
  missingParts,
  neighborPreview,
  roleName,
  splitBlocks,
  systemPromptText,
  tokensText,
  wholeParts,
} from "../../lib/messageView.ts";
import { messagePath, sessionPath, sessionsPath } from "../../lib/router.ts";
import type { Source } from "../../lib/source.ts";
import { displayName } from "../../lib/sessionFilters.ts";
import { type Block, type Entry, type Message, type MessagePage as Loaded, type MessageRef, Sessions } from "../../mygo.ts";
import { errorText, useApp, useScreenKeys } from "../context.ts";
import type { Scope } from "../session/Conversation.tsx";
import { type PanelSection, RightPanel, usePanel } from "../session/RightPanel.tsx";
import { ToolCall } from "../session/ToolCall.tsx";
import { Collapsible, MessageBlocks, Omitted, ShowFull, useFull } from "../session/Turn.tsx";
import { showToast } from "../Toasts.tsx";
import { TopBar } from "../TopBar.tsx";

const RAIL = [
  { id: "message", icon: "📄", label: "Message" },
  { id: "in-session", icon: "💬", label: "In this session" },
];
const SECTION_IDS = RAIL.map((section) => section.id);

// A message is not paged: this keeps one of hundreds of tool calls from stalling
// the page. The app cuts what is long in it and leaves out what there is no room
// for; all of that is there for the asking.
const CALLS = 50;
// The parts of a system prompt asked for at a time.
const PARTS = 50;

export function MessagePage({ source, file, messageId }: { source: Source; file: string; messageId: string }) {
  const { router, sessions } = useApp();
  const [page, setPage] = useState<Loaded | null>(null);
  const [failure, setFailure] = useState<string | null>(null);
  const [latest] = useState(createLatest);
  /** Whether a message is on the page now. */
  const shown = useRef(false);
  shown.current = page !== null;
  // Read again with the list of sessions: the file may have grown.
  useEffect(() => {
    const isLatest = latest.take();
    Sessions.message(source, file, messageId).then(
      (loaded) => {
        if (!isLatest()) return;
        setPage(loaded);
        setFailure(null);
      },
      (error) => {
        if (!isLatest()) return;
        const message = errorText(error);
        setFailure(message);
        // What is shown stays, unless the file is gone.
        if (message === "not found") setPage(null);
        else if (shown.current) showToast(`Error: ${message}`);
      },
    );
  }, [source, file, messageId, sessions, latest]);

  const pathTo = (ref: MessageRef | undefined) => (ref ? messagePath(source, file, ref.id) : null);
  const go = (ref: MessageRef | undefined) => {
    const path = pathTo(ref);
    if (path !== null) router.navigate(path);
  };
  useScreenKeys({ next: () => go(page?.next), previous: () => go(page?.previous) });
  const panel = usePanel(SECTION_IDS, SECTION_IDS);

  const listed = sessions.sessions.find((row) => row.file === file);
  const named = page ?? listed;
  const name = named ? displayName(named) : file;
  const entry = page?.found ? page.entry : undefined;
  const message = entry?.message;

  const sections = (page: Loaded, entry: Entry, message: Message): PanelSection[] => [
    {
      ...RAIL[0]!,
      status: "ok",
      preview: `${page.position} / ${page.total}`,
      content: () => (
        <dl className="facts">
          <dt>role</dt>
          <dd>{roleName(message.role)}</dd>
          <dt>position</dt>
          <dd>
            {page.position} / {page.total}
          </dd>
          <dt>parent</dt>
          <dd>{entry.parentId || "—"}</dd>
          <dt>id</dt>
          <dd>{entry.id}</dd>
          <dt>tokens</dt>
          <dd>{message.usage ? tokensText(message.usage) : "—"}</dd>
          <dt>cost</dt>
          <dd>{costText(message) || "—"}</dd>
        </dl>
      ),
    },
    {
      ...RAIL[1]!,
      status: "ok",
      preview: `${page.userMessages.length} user turns`,
      content: () => <Turns source={source} file={file} page={page} />,
    },
  ];

  return (
    <>
      <TopBar
        source={source}
        crumbs={[
          { label: "Sessions", href: sessionsPath(source) },
          { label: name, href: sessionPath(source, file) ?? sessionsPath(source) },
          ...(entry ? [{ label: `message ${page!.position} of ${page!.total}` }] : []),
        ]}
        actions={
          entry && (
            <>
              <button
                type="button"
                className="button"
                title="Previous message (k)"
                disabled={pathTo(page!.previous) === null}
                onClick={() => go(page!.previous)}
              >
                ↑ Previous
              </button>
              <button
                type="button"
                className="button"
                title="Next message (j)"
                disabled={pathTo(page!.next) === null}
                onClick={() => go(page!.next)}
              >
                ↓ Next
              </button>
            </>
          )
        }
      />
      <div className="with-rail">
        <div className="content message-page">
          {page && entry && message ? (
            <>
              <header className="message-header">
                <span className="chip">{roleName(message.role)}</span>
                <h1>{messageTitle(message.role, entry.time)}</h1>
              </header>
              <p className="session-about">{infoParts(message, entry.id).join(" · ")}</p>
              <Body entry={entry} message={message} source={source} file={file} />
              <nav className="neighbors" aria-label="Neighboring messages">
                <Neighbor label="← previous" message={page.previous} path={pathTo(page.previous)} />
                <Neighbor label="next →" message={page.next} path={pathTo(page.next)} />
              </nav>
            </>
          ) : page ? (
            <p>Message {messageId} not found in this session.</p>
          ) : failure === null ? (
            <p className="muted">Loading…</p>
          ) : (
            <p className="error" role="alert">
              {failure === "not found" ? "Session not found" : `Error: ${failure}`}
            </p>
          )}
        </div>
        <RightPanel panel={panel} rail={RAIL} sections={page && entry && message ? sections(page, entry, message) : null} />
      </div>
    </>
  );
}

function Body({ entry, message, source, file }: { entry: Entry; message: Message; source: Source; file: string }) {
  const scope: Scope = { source, file, agentId: "", depth: 0, showAll: false, messageId: entry.id };
  if (message.role === "system-prompt") return <SystemPrompt source={source} file={file} entry={entry} message={message} />;
  const { content, calls } = splitBlocks(message.blocks);
  const classes = ["message", `message-${message.role}`];
  if (message.apiError) classes.push("failed");
  return (
    <>
      {content.length > 0 && (
        <div className={classes.join(" ")}>
          <MessageBlocks entry={entry} message={{ ...message, blocks: content, omittedBlocks: 0 }} scope={scope} />
        </div>
      )}
      {calls.length > 0 && <Calls calls={calls} scope={scope} />}
      {/* Last, and with all the blocks: those left out can be of either kind. */}
      {message.omittedBlocks ? (
        <div className={classes.join(" ")}>
          <Omitted entry={entry} message={message} scope={scope} />
        </div>
      ) : null}
    </>
  );
}

function SystemPrompt({ source, file, entry, message }: { source: Source; file: string; entry: Entry; message: Message }) {
  const missing = missingParts(message);
  // Held here: what was fetched stays when the prompt is folded away.
  const full = useFull(async () => {
    const parts: Block[] = [];
    // One part an answer: the whole prompt can be too much for one.
    for (let i = 0; i < missing.length; i += PARTS) {
      const asked = missing.slice(i, i + PARTS).map((index) => Sessions.messageText(source, file, entry.id, index));
      parts.push(...(await Promise.all(asked)));
    }
    return parts;
  });
  return (
    <div className="message">
      <Collapsible label="system prompt">
        <pre className="system-prompt">{systemPromptText(wholeParts(message.blocks, full.value ?? []))}</pre>
        {!full.value && message.omittedBlocks ? <p className="muted">{message.omittedBlocks} more parts not shown</p> : null}
        {!full.value && missing.length > 0 && <ShowFull full={full} />}
      </Collapsible>
    </div>
  );
}

function Calls({ calls, scope }: { calls: Block[]; scope: Scope }) {
  const [count, setCount] = useState(CALLS);
  const left = calls.length - count;
  return (
    <section>
      <h2 className="calls-title">Tool calls · {calls.length}</h2>
      {calls.slice(0, count).map((call) => (
        <ToolCall key={call.index} block={call} scope={scope} open />
      ))}
      {left > 0 && (
        <div className="clipped">
          {left} more calls not shown ·{" "}
          <button type="button" className="link-button" onClick={() => setCount(count + CALLS)}>
            Show more
          </button>
        </div>
      )}
    </section>
  );
}

function Neighbor({ label, message, path }: { label: string; message: MessageRef | undefined; path: string | null }) {
  if (!message || path === null) return <span />;
  return (
    <a className="neighbor" href={path}>
      <span className="muted">
        {[label, roleName(message.role), message.time > 0 ? clockTime(message.time) : ""].filter(Boolean).join(" · ")}
      </span>
      <span className="neighbor-preview">{neighborPreview(message.preview)}</span>
    </a>
  );
}

// The user turns, the one the message belongs to marked.
function Turns({ source, file, page }: { source: Source; file: string; page: Loaded }) {
  if (page.userMessages.length === 0) return <p className="muted">No user messages.</p>;
  const current = currentTurn(page.nav, page.userMessages, page.entry?.id ?? "");
  return (
    <ul className="plain-list message-lines">
      {page.userMessages.map((message, i) => {
        const path = messagePath(source, file, message.id);
        const line = (
          <>
            <span className="muted">#{i + 1}</span> {message.preview}
          </>
        );
        return (
          <li key={message.id || i}>
            {path === null ? line : <a href={path}>{line}</a>}
            {i === current && <strong aria-current="true"> ◀ current</strong>}
          </li>
        );
      })}
    </ul>
  );
}
