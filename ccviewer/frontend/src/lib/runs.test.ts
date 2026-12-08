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

describe("askAll, the one question of the list", () => {
  const rows = [
    { id: "a", file: FILE },
    { id: "b", file: "p/b.jsonl" },
    { id: "constructor", file: "p/constructor.jsonl" },
  ];

  test("marks what the app names, by the id of each session", () => {
    const runs = createRunTracker();
    runs.askAll()(rows, { a: ["learnings", "summary"], elsewhere: ["summary"] });
    expect(runs.isRunning(FILE, "summary")).toBe(true);
    expect(runs.isRunning(FILE, "learnings")).toBe(true);
    expect(runs.isRunning("p/b.jsonl", "summary")).toBe(false);
    expect(runs.isRunning("p/constructor.jsonl", "summary")).toBe(false);
  });

  test("what it does not name of these sessions does not run", () => {
    const runs = createRunTracker();
    runs.report({ file: FILE, kind: "summary", state: "running" });
    runs.report({ file: "p/new.jsonl", kind: "summary", state: "running" });
    runs.askAll()(rows, {});
    expect(runs.isRunning(FILE, "summary")).toBe(false);
    // Not among the sessions asked about: the answer says nothing of it.
    expect(runs.isRunning("p/new.jsonl", "summary")).toBe(true);
  });

  test("an event that came after the question is newer than the answer", () => {
    const runs = createRunTracker();
    runs.report({ file: "p/b.jsonl", kind: "summary", state: "running" });
    const answer = runs.askAll();
    runs.report({ file: FILE, kind: "summary", state: "running" });
    runs.report({ file: FILE, kind: "summary", state: "done" });
    runs.report({ file: "p/b.jsonl", kind: "learnings", state: "running" });
    answer(rows, { a: ["summary"] });
    expect(runs.isRunning(FILE, "summary")).toBe(false);
    expect(runs.isRunning("p/b.jsonl", "learnings")).toBe(true);
    // Heard of before the question: the answer is newer.
    expect(runs.isRunning("p/b.jsonl", "summary")).toBe(false);
  });

  test("the events go on from the answer", () => {
    const runs = createRunTracker();
    let changes = 0;
    runs.subscribe(() => changes++);
    runs.askAll()(rows, { a: ["summary"] });
    runs.report({ file: "p/b.jsonl", kind: "summary", state: "running" });
    runs.report({ file: FILE, kind: "summary", state: "done" });
    expect(runs.isRunning(FILE, "summary")).toBe(false);
    expect(runs.isRunning("p/b.jsonl", "summary")).toBe(true);
    expect(changes).toBe(3);
    // A call of this window runs whatever the answer says.
    const end = runs.wait(FILE, "summary");
    runs.askAll()(rows, {});
    expect(runs.isRunning(FILE, "summary")).toBe(true);
    end();
    expect(runs.isRunning(FILE, "summary")).toBe(false);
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
