// A sub-agent a tool call ran: its type, description and cost, which open to
// its conversation (docs/plan/03-gap-decisions.md G5 item 5). One level deep.

import { useCallback } from "react";
import { money } from "../../lib/formats.ts";
import { Sessions, type SubagentInfo } from "../../mygo.ts";
import { type Scope, Transcript } from "./Conversation.tsx";
import { Collapsible } from "./Turn.tsx";
import { usePages } from "./usePages.ts";

export function SubagentBlock({
  info,
  id,
  scope,
}: {
  info: SubagentInfo;
  /** What the app knows it by: the call that ran it, or its own id if none did. */
  id: string;
  scope: Scope;
}) {
  const label = ["Sub-agent", info.agentType, info.description, money(info.cost, info.unknownPrice)]
    .filter(Boolean)
    .join(" · ");
  return (
    <div className="subagent">
      {scope.depth > 0 ? (
        <div className="muted">{label}</div>
      ) : (
        <Collapsible label={label}>
          <SubagentConversation agentId={info.agentId} id={id} scope={scope} />
        </Collapsible>
      )}
    </div>
  );
}

function SubagentConversation({ agentId, id, scope }: { agentId: string; id: string; scope: Scope }) {
  const { file } = scope;
  const load = useCallback((from: number, count: number) => Sessions.subagent(scope.source, file, id, from, count), [scope.source, file, id]);
  const pages = usePages(load);
  return (
    <Transcript
      pages={pages}
      turns={pages.page?.turns ?? []}
      scope={{ ...scope, agentId, depth: scope.depth + 1, messageId: undefined }}
    />
  );
}
