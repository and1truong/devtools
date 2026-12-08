// The generations of insights, shared by the screens (gap G6). It listens from
// the start of the page, so that a screen opened later knows what runs.

import { useSyncExternalStore } from "react";
import { createRunTracker, failureToast } from "../lib/runs.ts";
import { events, Insights } from "../mygo.ts";
import { checkClaude } from "./claudeStatus.ts";
import { errorText } from "./context.ts";
import { showToast } from "./Toasts.tsx";

const runs = createRunTracker();
events.insightProgress.on((progress) => runs.report(progress));

export function useInsightRunning(file: string, kind: string): boolean {
  return useSyncExternalStore(runs.subscribe, () => runs.isRunning(file, kind));
}

/** Generates an insight, running until the app answers. */
export async function generateInsight(file: string, kind: string): Promise<void> {
  const end = runs.wait(file, kind);
  try {
    await Insights.create(file, kind);
  } finally {
    end();
  }
}

/**
 * Generates the summary for a button of a screen, which may be left meanwhile.
 * A failure is said in a toast; being canceled is not one. The shell reloads
 * the list when the summary is done.
 */
export function summarize(file: string): void {
  generateInsight(file, "summary").catch((error) => {
    const toast = failureToast(runs.ended(file, "summary"), errorText(error));
    if (toast === null) return;
    showToast(toast);
    // The run may have found that claude is gone.
    checkClaude(false);
  });
}

/** Asks whether a generation runs that began before this page heard of any. */
export function askInsightRunning(id: string, file: string, kind: string): void {
  const answer = runs.ask(file, kind);
  // Only a hint: asking to generate says "already generating" anyway.
  Insights.running(id).then(
    (kinds) => answer(kinds.includes(kind)),
    () => {},
  );
}

const asked = new Set<string>();

/**
 * The same, once for the page: for the rows of the list, which come and go with
 * every filter. What starts later is heard of in the events.
 */
export function askInsightRunningOnce(id: string, file: string, kind: string): void {
  const entry = `${kind}\n${file}`;
  if (asked.has(entry)) return;
  asked.add(entry);
  askInsightRunning(id, file, kind);
}
