// How often each tool was used, and the thinking levels (spec 02b section 9.4).

import { count } from "../../lib/formats.ts";
import { toolBars } from "../../lib/sessionPanel.ts";
import type { Stats } from "../../mygo.ts";

export function ToolsSection({ stats }: { stats: Stats }) {
  return (
    <>
      {stats.tools.length === 0 ? (
        <p className="muted">No tool calls.</p>
      ) : (
        <ul className="plain-list tool-bars">
          {toolBars(stats.tools).map((tool) => (
            <li key={tool.name}>
              <div className="tool-bar-label">
                <span>{tool.name}</span>
                <span className="muted">{count(tool.count)}</span>
              </div>
              <div className="tool-bar" style={{ width: `${tool.percent}%` }} />
            </li>
          ))}
        </ul>
      )}
      {stats.efforts.length > 0 && (
        <div className="chips">
          {stats.efforts.map((effort) => (
            <span key={effort.name} className="chip">
              {effort.name} × {effort.count}
            </span>
          ))}
        </div>
      )}
    </>
  );
}
