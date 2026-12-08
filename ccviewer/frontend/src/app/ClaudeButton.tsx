// A button that has Claude Code do something. While Claude Code cannot be run
// it is disabled, and its tooltip says why and offers to look again (gap G6).

import type { ReactNode } from "react";
import { checkClaude, useClaudeStatus } from "./claudeStatus.ts";

export function ClaudeButton({
  className,
  label,
  title,
  busy = false,
  align = "right",
  onClick,
  children,
}: {
  className: string;
  /** For a button that shows an icon only. */
  label?: string;
  title?: string;
  /** A generation is under way: the button waits for it. */
  busy?: boolean;
  /** The side of the button the tooltip lines up with. */
  align?: "left" | "right";
  onClick(): void;
  children: ReactNode;
}) {
  const { status, checking } = useClaudeStatus();
  if (busy || !status || status.claudeAvailable) {
    return (
      <button type="button" className={className} aria-label={label} title={title} disabled={busy} onClick={onClick}>
        {children}
      </button>
    );
  }
  return (
    <span className="tip-host">
      {/* Not "disabled": it keeps the focus, which shows the tooltip. */}
      <button type="button" className={`${className} unavailable`} aria-label={label} aria-disabled="true">
        {children}
      </button>
      <span className={`tip tip-${align}`} role="tooltip">
        {status.problem}{" "}
        <button type="button" className="link-button" disabled={checking} onClick={() => checkClaude(true)}>
          {checking ? "Checking…" : "Check again"}
        </button>
      </span>
    </span>
  );
}
