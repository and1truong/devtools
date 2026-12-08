// The generations of insights, shared by the screens (gap G6). It listens from
// the start of the page, so that a screen opened later knows what runs.

import { useSyncExternalStore } from "react";
import { createRunTracker } from "../lib/runs.ts";
import { events, Insights } from "../mygo.ts";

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

/** Asks whether a generation runs that began before this page heard of any. */
export function askInsightRunning(id: string, file: string, kind: string): void {
  const answer = runs.ask(file, kind);
  // Only a hint: asking to generate says "already generating" anyway.
  Insights.running(id).then(
    (kinds) => answer(kinds.includes(kind)),
    () => {},
  );
}
