// The user messages of a session (spec 02b section 9.6): a click goes to the
// message in the conversation, a Cmd+click opens its page in a new window.

import { clockTime, shortDateTime } from "../../lib/formats.ts";
import { messagePath } from "../../lib/router.ts";
import { sourceOfFile } from "../../lib/source.ts";
import type { MessageRef } from "../../mygo.ts";

export function InThisSession({
  file,
  messages,
  onOpen,
}: {
  file: string;
  messages: readonly MessageRef[];
  onOpen(id: string): void;
}) {
  if (messages.length === 0) return <p className="muted">No user messages.</p>;
  return (
    <ul className="plain-list message-lines">
      {messages.map((message, i) => {
        const path = messagePath(sourceOfFile(file), file, message.id);
        const line = (
          <>
            {message.time > 0 && (
              <span className="muted" title={shortDateTime(message.time)}>
                {clockTime(message.time)}{" "}
              </span>
            )}
            {message.preview}
          </>
        );
        return (
          <li key={message.id || i}>
            {path === null ? (
              line
            ) : (
              <a
                href={path}
                onClick={(event) => {
                  // Any other click is the shell's.
                  if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return;
                  event.preventDefault();
                  onOpen(message.id);
                }}
              >
                {line}
              </a>
            )}
          </li>
        );
      })}
    </ul>
  );
}
