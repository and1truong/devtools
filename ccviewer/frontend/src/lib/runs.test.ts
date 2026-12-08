import { describe, expect, test } from "bun:test";
import { createRunTracker, failureToast } from "./runs.ts";

const FILE = "p/a.jsonl";

describe("createRunTracker", () => {
  test("follows the events of the app, per file and kind", () => {
    const runs = createRunTracker();
    runs.report({ file: FILE, kind: "summary", state: "running" });
    expect(runs.isRunning(FILE, "summary")).toBe(true);
    expect(runs.isRunning(FILE, "learnings")).toBe(false);
    expect(runs.isRunning("p/b.jsonl", "summary")).toBe(false);
    for (const state of ["done", "failed", "canceled"]) {
      runs.report({ file: FILE, kind: "summary", state: "running" });
      runs.report({ file: FILE, kind: "summary", state });
      expect(runs.isRunning(FILE, "summary")).toBe(false);
    }
  });

  test("a call of this window runs until it ends", () => {
    const runs = createRunTracker();
    const end = runs.wait(FILE, "summary");
    expect(runs.isRunning(FILE, "summary")).toBe(true);
    end();
    expect(runs.isRunning(FILE, "summary")).toBe(false);
  });

  test("a call refused as already generating leaves the other one running", () => {
    const runs = createRunTracker();
    runs.report({ file: FILE, kind: "summary", state: "running" });
    runs.wait(FILE, "summary")();
    expect(runs.isRunning(FILE, "summary")).toBe(true);
  });

  test("takes the answer about what runs, unless an event is newer", () => {
    const runs = createRunTracker();
    runs.ask(FILE, "summary")(true);
    expect(runs.isRunning(FILE, "summary")).toBe(true);
    runs.ask(FILE, "summary")(false);
    expect(runs.isRunning(FILE, "summary")).toBe(false);

    const late = runs.ask(FILE, "summary");
    runs.report({ file: FILE, kind: "summary", state: "done" });
    late(true);
    expect(runs.isRunning(FILE, "summary")).toBe(false);
  });

  test("tells of changes only", () => {
    const runs = createRunTracker();
    let changes = 0;
    const stop = runs.subscribe(() => changes++);
    runs.report({ file: FILE, kind: "summary", state: "running" });
    runs.report({ file: FILE, kind: "summary", state: "running" });
    expect(changes).toBe(1);
    runs.report({ file: FILE, kind: "summary", state: "done" });
    expect(changes).toBe(2);
    stop();
    runs.report({ file: FILE, kind: "summary", state: "running" });
    expect(changes).toBe(2);
  });
});

describe("failureToast", () => {
  test("says why a generation failed", () => {
    expect(failureToast("summary", "failed", "Claude Code CLI timed out")).toBe("Summarize failed: Claude Code CLI timed out");
    // Refused before it started: no end is reported.
    expect(failureToast("summary", undefined, "already generating")).toBe("Summarize failed: already generating");
  });

  test("names the kind of any other insight", () => {
    expect(failureToast("learnings", "failed", "timed out")).toBe("Generate learnings failed: timed out");
  });

  test("a canceled generation did not fail", () => {
    expect(failureToast("summary", "canceled", "context canceled")).toBeNull();
    expect(failureToast("learnings", "canceled", "context canceled")).toBeNull();
  });

  test("goes by the end of the call's own generation", () => {
    const runs = createRunTracker();
    runs.report({ file: FILE, kind: "summary", state: "running" });
    runs.report({ file: FILE, kind: "summary", state: "canceled" });
    expect(runs.ended(FILE, "summary")).toBe("canceled");
    const end = runs.wait(FILE, "summary");
    expect(runs.ended(FILE, "summary")).toBeUndefined();
    runs.report({ file: FILE, kind: "summary", state: "running" });
    runs.report({ file: FILE, kind: "summary", state: "failed" });
    end();
    expect(runs.ended(FILE, "summary")).toBe("failed");
    expect(runs.ended(FILE, "learnings")).toBeUndefined();
  });
});
