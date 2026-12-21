// The sources of sessions the app shows. A source names where a session comes
// from: Claude Code transcripts, or the database of the Devin CLI.

export type Source = "claude" | "devin";

export const SOURCES: readonly Source[] = ["claude", "devin"];

export function isSource(value: string): value is Source {
  return value === "claude" || value === "devin";
}

/**
 * The source a session key belongs to. A Claude Code key is the path of its
 * transcript and ends in ".jsonl"; the id of a Devin session has no dot, as a
 * session id never does.
 */
export function sourceOfFile(file: string): Source {
  return file.endsWith(".jsonl") ? "claude" : "devin";
}
