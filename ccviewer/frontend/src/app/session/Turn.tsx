// A turn with its footer, and the messages: their text, thinking and tool calls
// (docs/plan/03-gap-decisions.md G5 items 5 and 6).

import { type ReactNode, useState } from "react";
import { type Item, omittedIndexes, turnFooter } from "../../lib/conversation.ts";
import { shortDateTime } from "../../lib/formats.ts";
import { messagePath } from "../../lib/router.ts";
import { type Block, type Entry, type Message, Sessions, type Turn as TurnTotals } from "../../mygo.ts";
import { errorText } from "../context.ts";
import { Markdown } from "../Markdown.tsx";
import { Items, type Scope } from "./Conversation.tsx";
import { ToolCall } from "./ToolCall.tsx";

export function Turn({ turn, done, items, scope }: { turn: TurnTotals; done: boolean; items: Item[]; scope: Scope }) {
  return (
    <div className={turn.hot ? "turn hot" : "turn"}>
      <Items items={items} scope={scope} />
      {done && (
        <div className="turn-footer">
          {turn.hot && (
            <span className="hot-badge" role="img" aria-label="Hot turn">
              🔥
            </span>
          )}
          {turnFooter(turn)}
        </div>
      )}
    </div>
  );
}

export function MessageCard({ entry, message, scope }: { entry: Entry; message: Message; scope: Scope }) {
  // The message page shows messages of the session's own transcript only.
  const path = scope.depth === 0 ? messagePath(scope.source, scope.file, entry.id) : null;
  const classes = ["message", `message-${message.role}`];
  if (message.apiError) classes.push("failed");
  return (
    <article className={classes.join(" ")} data-entry-id={scope.depth === 0 && entry.id ? entry.id : undefined}>
      <div className="message-meta">
        {entry.time > 0 && <span>{shortDateTime(entry.time)}</span>}
        {path !== null && (
          <a className="message-link" href={path} title="Open this message" aria-label="Open this message">
            🔗
          </a>
        )}
      </div>
      {message.role === "system-prompt" ? (
        <div>
          <Collapsible label="system prompt">
            <MessageBlocks entry={entry} message={message} scope={scope} />
          </Collapsible>
        </div>
      ) : (
        <MessageBlocks entry={entry} message={message} scope={scope} />
      )}
    </article>
  );
}

/** The blocks of a message; plain shows its text as written, not as Markdown. */
export function MessageBlocks({
  entry,
  message,
  scope,
  plain = false,
}: {
  entry: Entry;
  message: Message;
  scope: Scope;
  plain?: boolean;
}) {
  return (
    <>
      {message.blocks.map((block) => (
        <BlockView key={block.index} entry={entry} block={block} scope={scope} plain={plain} user={message.role === "user"} />
      ))}
      {message.omittedBlocks ? <Omitted entry={entry} message={message} scope={scope} plain={plain} /> : null}
    </>
  );
}

const BATCH = 50;

/**
 * The blocks a page had no room for, fetched when asked for. The message is the
 * one of the page, with all the blocks it lists: they say where the rest begin.
 */
export function Omitted({
  entry,
  message,
  scope,
  plain = false,
}: {
  entry: Entry;
  message: Message;
  scope: Scope;
  plain?: boolean;
}) {
  const [state, setState] = useState<{ blocks: Block[]; asked: number; done: boolean; loading: boolean; error: string }>({
    blocks: [],
    asked: 0,
    done: false,
    loading: false,
    error: "",
  });
  // The page counts the blocks to show. An index can belong to a tool result,
  // which is not one of them, so indexes are asked for until all are here.
  const remaining = (message.omittedBlocks ?? 0) - state.blocks.length;
  const more = async () => {
    const indexes = omittedIndexes(message.blocks, state.asked + remaining, state.asked, BATCH);
    setState((s) => ({ ...s, loading: true, error: "" }));
    const answers = await Promise.allSettled(
      indexes.map((index) => Sessions.block(scope.source, scope.file, scope.agentId, entry.index, index)),
    );
    // A tool result is no block to show: the app answers that there is none.
    const failed = answers.flatMap((a) => (a.status === "rejected" && errorText(a.reason) !== "not found" ? a.reason : []));
    if (failed.length > 0) {
      setState((s) => ({ ...s, loading: false, error: errorText(failed[0]) }));
      return;
    }
    const blocks = answers.flatMap((a) => (a.status === "fulfilled" ? a.value : []));
    setState((s) => ({
      blocks: [...s.blocks, ...blocks],
      asked: s.asked + indexes.length,
      // A whole batch with no block ends it.
      done: blocks.length === 0,
      loading: false,
      error: "",
    }));
  };
  return (
    <>
      {state.blocks.map((block) => (
        <BlockView key={block.index} entry={entry} block={block} scope={scope} plain={plain} user={message.role === "user"} />
      ))}
      {state.error && <p className="error">Error: {state.error}</p>}
      {remaining > 0 && !state.done && (
        <div className="clipped">
          {remaining} more blocks not shown ·{" "}
          <button type="button" className="link-button" disabled={state.loading} onClick={() => void more()}>
            {state.loading ? "Loading…" : "Show more"}
          </button>
        </div>
      )}
    </>
  );
}

function BlockView({
  entry,
  block,
  scope,
  plain,
  user,
}: {
  entry: Entry;
  block: Block;
  scope: Scope;
  plain: boolean;
  user: boolean;
}) {
  switch (block.type) {
    case "text":
      return <TextBlock entry={entry} block={block} scope={scope} plain={plain} className={user ? "user-text" : undefined} />;
    case "thinking":
      return (
        <div className="thinking">
          <Collapsible label={block.truncated ? "Thinking · clipped" : "Thinking"}>
            <TextBlock entry={entry} block={block} scope={scope} plain={plain} />
          </Collapsible>
        </div>
      );
    case "image":
      return (
        <p className="muted">
          <em>[image]</em>
        </p>
      );
    case "tool_use":
      return <ToolCall block={block} scope={scope} />;
    default:
      return <p className="muted">[{block.type}]</p>;
  }
}

function TextBlock({
  entry,
  block,
  scope,
  plain,
  className,
}: {
  entry: Entry;
  block: Block;
  scope: Scope;
  plain: boolean;
  className?: string;
}) {
  const { source, file, agentId, messageId } = scope;
  const full = useFull(() =>
    messageId === undefined
      ? Sessions.block(source, file, agentId, entry.index, block.index)
      : Sessions.messageText(source, file, messageId, block.index),
  );
  const text = full.value?.text ?? block.text ?? "";
  return (
    <div className={className}>
      {plain ? <div className="plain-text">{text}</div> : <Markdown source={text} autolink />}
      {block.truncated && !full.value && <ShowFull full={full} />}
    </div>
  );
}

// ---- What the page left out ----

export interface Full<T> {
  value: T | null;
  loading: boolean;
  error: string;
  load(): void;
}

/** The whole of something a page cut, fetched only when asked for. */
export function useFull<T>(fetch: () => Promise<T>): Full<T> {
  const [state, setState] = useState<{ value: T | null; loading: boolean; error: string }>({
    value: null,
    loading: false,
    error: "",
  });
  const load = () => {
    setState({ value: null, loading: true, error: "" });
    fetch().then(
      (value) => setState({ value, loading: false, error: "" }),
      (error) => setState({ value: null, loading: false, error: errorText(error) }),
    );
  };
  return { ...state, load };
}

export function ShowFull<T>({ full }: { full: Full<T> }) {
  return (
    <div className="clipped">
      Clipped ·{" "}
      <button type="button" className="link-button" disabled={full.loading} onClick={full.load}>
        {full.loading ? "Loading…" : "Show full"}
      </button>
      {full.error && <span className="error"> Error: {full.error}</span>}
    </div>
  );
}

/** What opens and closes; its content is built only while open. */
export function Collapsible({ label, children }: { label: ReactNode; children: ReactNode }) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <button type="button" className="disclosure" aria-expanded={open} onClick={() => setOpen(!open)}>
        {label}
      </button>
      {open && <div className="disclosed">{children}</div>}
    </>
  );
}
