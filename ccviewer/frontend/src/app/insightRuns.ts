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

/** Which of the kinds are being generated for the file. */
export function useRunningKinds(file: string, kinds: readonly string[]): string[] {
  // A string: the same value as long as nothing changes.
  const running = useSyncExternalStore(runs.subscribe, () =>
    JSON.stringify(kinds.filter((kind) => runs.isRunning(file, kind))),
  );
  return JSON.parse(running) as string[];
}

/** Generates an insight, running until the app answers. */
async function generateInsight(file: string, kind: string): Promise<void> {
  const end = runs.wait(file, kind);
  try {
    await Insights.create(file, kind);
  } finally {
    end();
  }
}

/**
 * Generates an insight for a button of a screen, which may be left meanwhile.
 * A failure is said in a toast; being canceled is not one. The shell reloads
 * the list when the insight is done, and with it the screen.
 */
export function generate(file: string, kind: string): void {
  generateInsight(file, kind).catch((error) => {
    const toast = failureToast(kind, runs.ended(file, kind), errorText(error));
    if (toast === null) return;
    showToast(toast);
    // The run may have found that claude is gone.
    checkClaude(false);
  });
}

export const summarize = (file: string): void => generate(file, "summary");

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
