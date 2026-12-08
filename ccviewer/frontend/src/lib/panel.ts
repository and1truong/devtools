// What the right panel of a session shows (spec 02b line 55): whether it is
// open, which of its sections are, and which the rail marks.

export interface PanelState {
  open: boolean;
  /** The sections that show their content. */
  expanded: readonly string[];
  /** Those whose content has been built: a section is, when it is first open. */
  built: readonly string[];
  /** The section last asked for. */
  active: string | null;
  /** The section to scroll to; n tells one request from the next. */
  scroll: { id: string; n: number } | null;
  /** Whether the sections are chosen, which a later default leaves alone. */
  settled: boolean;
}

export type PanelAction =
  /** A click on an icon of the rail. */
  | { type: "icon"; id: string }
  /** The number key of a section. */
  | { type: "show"; id: string }
  /** A click on the title of a section. */
  | { type: "title"; id: string }
  | { type: "expandAll"; ids: readonly string[] }
  | { type: "collapseAll" }
  | { type: "close" }
  | { type: "reopen" }
  /** What is open at first, once the screen knows. */
  | { type: "default"; ids: readonly string[] };

export function createPanel(open: boolean): PanelState {
  return { open, expanded: [], built: [], active: null, scroll: null, settled: false };
}

export function reducePanel(state: PanelState, action: PanelAction): PanelState {
  const next = apply(state, action);
  if (next === state) return state;
  // What is in sight is built, and stays so.
  const unbuilt = next.open ? next.expanded.filter((id) => !next.built.includes(id)) : [];
  return unbuilt.length > 0 ? { ...next, built: [...next.built, ...unbuilt] } : next;
}

function show(state: PanelState, id: string): PanelState {
  const scroll = { id, n: (state.scroll?.n ?? 0) + 1 };
  return { ...state, open: true, expanded: [id], active: id, scroll, settled: true };
}

function apply(state: PanelState, action: PanelAction): PanelState {
  switch (action.type) {
    case "icon": {
      const only = state.expanded.length === 1 && state.expanded[0] === action.id;
      return state.open && only ? { ...state, open: false, settled: true } : show(state, action.id);
    }
    case "show":
      return show(state, action.id);
    case "title": {
      const was = state.expanded.includes(action.id);
      const expanded = was ? state.expanded.filter((id) => id !== action.id) : [...state.expanded, action.id];
      return { ...state, expanded, active: was ? state.active : action.id, settled: true };
    }
    case "expandAll":
      return { ...state, expanded: [...action.ids], settled: true };
    case "collapseAll":
      return { ...state, expanded: [], settled: true };
    case "close":
      return state.open ? { ...state, open: false } : state;
    case "reopen":
      return state.open ? state : { ...state, open: true };
    case "default":
      return state.settled
        ? state
        : { ...state, expanded: [...action.ids], active: action.ids[0] ?? null, settled: true };
  }
}

/** The section the rail marks with a dot: only one that is in sight. */
export function markedSection({ open, active, expanded }: PanelState): string | null {
  return open && active !== null && expanded.includes(active) ? active : null;
}
