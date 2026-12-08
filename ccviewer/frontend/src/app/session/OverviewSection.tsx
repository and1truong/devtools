// The figures of a session and where it ran (spec 02b section 9.3, gap G3).

import { count, money, shortDateTime, tildePath } from "../../lib/formats.ts";
import { activeTime, fileSize, times, toolCallsLine } from "../../lib/sessionPanel.ts";
import type { Detail } from "../../mygo.ts";

export function OverviewSection({ detail }: { detail: Detail }) {
  const { stats, unknownPrice } = detail;
  const active = activeTime(stats);
  const when = (ms: number) => (ms ? shortDateTime(ms) : "—");
  return (
    <>
      <div className="metrics">
        <Metric value={count(stats.messages)} label="messages" />
        <Metric value={money(detail.cost, unknownPrice)} label="total cost">
          {detail.costSub > 0 && <div className="metric-label">of which sub-agents {money(detail.costSub, unknownPrice)}</div>}
        </Metric>
        <Metric value={toolCallsLine(stats)} label="tool calls" />
        <Metric value={active.value} label={active.label} />
      </div>
      <dl className="facts">
        <dt>cwd</dt>
        <dd>{detail.cwd ? tildePath(detail.cwd) : "—"}</dd>
        <dt>started</dt>
        <dd>{when(stats.started)}</dd>
        <dt>last entry</dt>
        <dd>{when(stats.lastActive)}</dd>
        <dt>thinking blocks</dt>
        <dd>{count(stats.thinkingBlocks)}</dd>
        <dt>stop reasons</dt>
        <dd>{times(stats.stopReasons) || "—"}</dd>
        <dt>file size</dt>
        <dd>{fileSize(detail.size)}</dd>
        <dt>id</dt>
        <dd>{detail.id}</dd>
        {detail.badLines > 0 && (
          <>
            <dt>unreadable lines</dt>
            <dd>{count(detail.badLines)}</dd>
          </>
        )}
        {detail.unreadableSubagents > 0 && (
          <>
            <dt>unreadable sub-agents</dt>
            <dd>{count(detail.unreadableSubagents)}</dd>
          </>
        )}
      </dl>
    </>
  );
}

function Metric({ value, label, children }: { value: string; label: string; children?: React.ReactNode }) {
  return (
    <div className="metric">
      <div className="metric-value">{value}</div>
      <div className="metric-label">{label}</div>
      {children}
    </div>
  );
}
