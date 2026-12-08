// The right panel of a session and of a message, with the section rail beside it
// (spec 02b line 55).

import { type ReactNode, useEffect, useReducer, useRef } from "react";
import { createPanel, markedSection, type PanelAction, type PanelState, reducePanel } from "../../lib/panel.ts";
import type { Status } from "../../lib/sessionPanel.ts";
import { prefs } from "../../lib/storage.ts";
import { useScreenKeys } from "../context.ts";
import { type RailSection, SectionRail } from "../SectionRail.tsx";

export interface PanelSection extends RailSection {
  status: Status;
  /** The line a collapsed section shows. */
  preview: string;
  /** Called only once the section has been open. */
  content(): ReactNode;
}

export interface Panel {
  state: PanelState;
  dispatch(action: PanelAction): void;
}

/**
 * The panel of a screen whose sections have these ids, in the order of the keys
 * 1 to 9. defaults names those open at first, null while that is not known.
 */
export function usePanel(ids: readonly string[], defaults: readonly string[] | null): Panel {
  const [state, dispatch] = useReducer(reducePanel, undefined, () => createPanel(prefs.railOpen.get()));
  useEffect(() => prefs.railOpen.set(state.open), [state.open]);

  const key = defaults?.join(" ");
  useEffect(() => {
    if (key !== undefined) dispatch({ type: "default", ids: key.split(" ") });
  }, [key]);

  useScreenKeys({
    section: (number) => {
      const id = ids[number - 1];
      if (id !== undefined) dispatch({ type: "show", id });
    },
    closePanel: () => dispatch({ type: "close" }),
  });
  return { state, dispatch };
}

/**
 * The panel and its rail, for the end of a ".with-rail". Without sections, while
 * the screen loads, the rail stands alone.
 */
export function RightPanel({
  panel: { state, dispatch },
  rail,
  sections,
  title = "Session",
}: {
  panel: Panel;
  rail: readonly RailSection[];
  sections: readonly PanelSection[] | null;
  title?: string;
}) {
  const body = useRef<HTMLDivElement>(null);
  const { scroll } = state;
  const ready = sections !== null;
  useEffect(() => {
    const list = body.current;
    const section = scroll && list?.querySelector(`[data-section="${scroll.id}"]`);
    // Within the panel only: the page stays where it is.
    if (list && section) list.scrollTop += section.getBoundingClientRect().top - list.getBoundingClientRect().top;
  }, [scroll, ready]);

  return (
    <>
      {sections && (
        <aside className="side-panel" aria-label={title} hidden={!state.open}>
          <div className="side-panel-head">
            <h2>{title}</h2>
            <button
              type="button"
              className="link-button"
              onClick={() => dispatch({ type: "expandAll", ids: sections.map((section) => section.id) })}
            >
              Expand all
            </button>
            <button type="button" className="link-button" onClick={() => dispatch({ type: "collapseAll" })}>
              Collapse all
            </button>
            <button
              type="button"
              className="icon-button"
              aria-label="Close panel"
              title="Close panel (Esc)"
              onClick={() => dispatch({ type: "close" })}
            >
              ×
            </button>
          </div>
          <div className="side-panel-body" ref={body}>
            {sections.map((section) => {
              const expanded = state.expanded.includes(section.id);
              return (
                <section key={section.id} className="panel-section" data-section={section.id}>
                  <h3>
                    <button
                      type="button"
                      className="disclosure"
                      aria-expanded={expanded}
                      onClick={() => dispatch({ type: "title", id: section.id })}
                    >
                      {section.label}
                    </button>
                    {!expanded && <span className={`status-dot ${section.status}`} title={section.status} />}
                  </h3>
                  {!expanded && <div className="panel-preview">{section.preview}</div>}
                  {state.built.includes(section.id) && <div hidden={!expanded}>{section.content()}</div>}
                </section>
              );
            })}
          </div>
          <div className="side-panel-foot">
            <button
              type="button"
              className="icon-button"
              aria-label="Collapse panel"
              title="Collapse panel"
              onClick={() => dispatch({ type: "close" })}
            >
              »
            </button>
          </div>
        </aside>
      )}
      <SectionRail
        sections={rail}
        statuses={sections ? Object.fromEntries(sections.map((section) => [section.id, section.status])) : undefined}
        active={sections ? markedSection(state) : null}
        onSelect={(id) => dispatch({ type: "icon", id })}
        onReopen={state.open ? undefined : () => dispatch({ type: "reopen" })}
      />
    </>
  );
}
