// The section rail on the right of a session (spec 01 line 39, 02b line 55): a
// floating card of icons that grow like a dock near the pointer.

import { type MouseEvent, useState } from "react";
import { dockScale } from "../lib/dock.ts";
import type { Status } from "../lib/sessionPanel.ts";

export interface RailSection {
  id: string;
  icon: string;
  label: string;
}

export function SectionRail({
  sections,
  statuses,
  active,
  onSelect,
  onReopen,
}: {
  sections: readonly RailSection[];
  /** The dot of each section, once known. */
  statuses?: Record<string, Status>;
  active: string | null;
  onSelect(id: string): void;
  /** Given while the panel is closed. */
  onReopen?: () => void;
}) {
  const [scales, setScales] = useState<number[]>([]);
  const [bounce, setBounce] = useState({ id: "", n: 0 });

  // The buttons keep their place and size: only what is in them grows.
  const magnify = (event: MouseEvent<HTMLElement>) => {
    const buttons = event.currentTarget.querySelectorAll(".section-rail-item");
    setScales(
      [...buttons].map((button) => {
        const { top, height } = button.getBoundingClientRect();
        return dockScale(event.clientY - (top + height / 2));
      }),
    );
  };

  return (
    <div className="section-rail-column">
      <nav className="section-rail" aria-label="Sections" onMouseMove={magnify} onMouseLeave={() => setScales([])}>
        {sections.map((section, i) => {
          const status = statuses?.[section.id];
          return (
            <button
              key={section.id}
              type="button"
              className="section-rail-item"
              aria-label={status ? `${section.label} (${status})` : section.label}
              aria-pressed={section.id === active}
              data-tooltip={`${section.label} [${i + 1}]`}
              onClick={() => {
                setBounce((was) => ({ id: section.id, n: was.n + 1 }));
                onSelect(section.id);
              }}
            >
              <span className="rail-icon" style={{ transform: `scale(${scales[i] ?? 1})` }} aria-hidden="true">
                {/* A new key starts the bounce anew; reduced motion turns it off. */}
                <span
                  key={bounce.id === section.id ? bounce.n : 0}
                  className={bounce.id === section.id ? "bounce" : undefined}
                >
                  {section.icon}
                </span>
                {status && <span className={`status-dot ${status}`} />}
              </span>
            </button>
          );
        })}
        {onReopen && (
          <button type="button" className="icon-button" aria-label="Open panel" title="Open panel" onClick={onReopen}>
            «
          </button>
        )}
      </nav>
    </div>
  );
}
