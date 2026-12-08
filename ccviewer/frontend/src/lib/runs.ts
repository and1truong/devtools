// Which insights are being generated, as far as this window knows (gap G6):
// what it asked for itself and is waiting on, and what the app reports. A
// generation goes on when the screen that started it is left (decision C6).

export interface Progress {
  file: string;
  kind: string;
  /** "running", "done", "failed" or "canceled". */
  state: string;
}

/**
 * The toast for a generation this window asked for that gave nothing, or null.
 * One that was canceled, by hand, by moving the session to the Trash or with a
 * window, did not fail.
 */
export function failureToast(kind: string, ended: string | undefined, message: string): string | null {
  if (ended === "canceled") return null;
  return `${kind === "summary" ? "Summarize" : `Generate ${kind}`} failed: ${message}`;
}

export function createRunTracker() {
  const waiting = new Set<string>();
  const reported = new Set<string>();
  // How often the app has said something about a generation.
  const heard = new Map<string, number>();
  // How the last generation reported ended.
  const ends = new Map<string, string>();
  const listeners = new Set<() => void>();

  const key = (file: string, kind: string) => `${kind}\n${file}`;
  const change = (set: Set<string>, entry: string, on: boolean) => {
    if (set.has(entry) === on) return;
    if (on) set.add(entry);
    else set.delete(entry);
    for (const listener of listeners) listener();
  };

  return {
    isRunning(file: string, kind: string): boolean {
      const entry = key(file, kind);
      return waiting.has(entry) || reported.has(entry);
    },
    /**
     * Marks a call of this window as under way. Call the result when it ends,
     * which says nothing of a generation someone else started.
     */
    wait(file: string, kind: string): () => void {
      const entry = key(file, kind);
      // What ended before this call says nothing of it.
      ends.delete(entry);
      change(waiting, entry, true);
      return () => change(waiting, entry, false);
    },
    /** "done", "failed" or "canceled" once reported, since the last wait. */
    ended(file: string, kind: string): string | undefined {
      return ends.get(key(file, kind));
    },
    /** A progress event of the app. */
    report({ file, kind, state }: Progress): void {
      const entry = key(file, kind);
      heard.set(entry, (heard.get(entry) ?? 0) + 1);
      if (state === "running") ends.delete(entry);
      else ends.set(entry, state);
      change(reported, entry, state === "running");
    },
    /**
     * For asking the app what runs: call before asking, and give the result the
     * answer. An event that came in between is newer than the answer.
     */
    ask(file: string, kind: string): (running: boolean) => void {
      const entry = key(file, kind);
      const before = heard.get(entry);
      return (running) => {
        if (heard.get(entry) === before) change(reported, entry, running);
      };
    },
    subscribe(listener: () => void): () => void {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  };
}
