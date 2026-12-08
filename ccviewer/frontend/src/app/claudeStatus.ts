// Whether Claude Code can be run, shared by the buttons that need it (gap G6).
// Finding out can take seconds: nothing waits for it, and until it is known the
// buttons work, as asking to generate says why it cannot.

import { useSyncExternalStore } from "react";
import { createLatest } from "../lib/latest.ts";
import { type ClaudeStatus, Insights } from "../mygo.ts";

interface State {
  status: ClaudeStatus | null;
  checking: boolean;
}

let state: State = { status: null, checking: false };
const listeners = new Set<() => void>();
const latest = createLatest();

function set(next: State): void {
  state = next;
  for (const listener of listeners) listener();
}

/** With recheck claude is looked for afresh. */
export function checkClaude(recheck: boolean): void {
  const isLatest = latest.take();
  set({ ...state, checking: true });
  Insights.status(recheck).then(
    (status) => isLatest() && set({ status, checking: false }),
    // Not known then: what was known stays.
    () => isLatest() && set({ ...state, checking: false }),
  );
}

// Claude Code may have been installed while the user was away.
function onFocus(): void {
  if (!state.checking) checkClaude(true);
}

function subscribe(listener: () => void): () => void {
  if (listeners.size === 0) {
    window.addEventListener("focus", onFocus);
    // After this call: telling listeners from inside it is not allowed.
    queueMicrotask(() => !state.checking && checkClaude(false));
  }
  listeners.add(listener);
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) window.removeEventListener("focus", onFocus);
  };
}

export function useClaudeStatus(): State {
  return useSyncExternalStore(subscribe, () => state);
}
