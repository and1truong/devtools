// The models of a session and where its tokens went (spec 02b section 9.5).

import { compact } from "../../lib/formats.ts";
import { tokenParts } from "../../lib/sessionPanel.ts";
import type { Stats } from "../../mygo.ts";

export function ModelsSection({ stats }: { stats: Stats }) {
  const { parts, total } = tokenParts(stats.usage);
  return (
    <>
      <div className="chips">
        {stats.models.map((model) => (
          <span key={model.name} className="chip chip-project">
            {model.name} × {model.switches}
          </span>
        ))}
      </div>
      <div className="token-bar" aria-hidden="true">
        {parts.map((part) => (
          <span key={part.key} className={`token-${part.key}`} style={{ width: `${part.percent}%` }} />
        ))}
      </div>
      <ul className="plain-list token-legend">
        {parts.map((part) => (
          <li key={part.key}>
            <span className={`token-swatch token-${part.key}`} aria-hidden="true" />
            {part.label} <span className="muted">{compact(part.value)}</span>
          </li>
        ))}
      </ul>
      <div className="muted">{compact(total)} tokens in total</div>
    </>
  );
}
