import { describe, expect, test } from "bun:test";
import {
  automaticLabel,
  deleteInsightConfirm,
  projectChoices,
  splitTags,
  summaryParts,
  typedTags,
} from "./sessionEdit.ts";

describe("tags", () => {
  test("a comma ends a tag", () => {
    expect(typedTags("bug")).toEqual({ add: [], rest: "bug" });
    expect(typedTags("bug,")).toEqual({ add: ["bug"], rest: "" });
    expect(typedTags(" bug ,, wip ,ne")).toEqual({ add: ["bug", "wip"], rest: "ne" });
    expect(typedTags(",")).toEqual({ add: [], rest: "" });
  });

  test("a list is split at its commas", () => {
    expect(splitTags(" a, b c ,,")).toEqual(["a", "b c"]);
    expect(splitTags("  ")).toEqual([]);
  });
});

describe("project menu", () => {
  test("names where the automatic project comes from", () => {
    expect(automaticLabel("garden")).toBe("Automatic (from cwd: garden)");
    expect(automaticLabel("")).toBe("Automatic (from cwd: none)");
  });

  test("searches without regard to case", () => {
    const projects = [
      { name: "Garden", count: 1, registered: true },
      { name: "shed", count: 0, registered: false },
    ];
    expect(projectChoices(projects, "").map((p) => p.name)).toEqual(["Garden", "shed"]);
    expect(projectChoices(projects, " GAR ").map((p) => p.name)).toEqual(["Garden"]);
    expect(projectChoices(projects, "x")).toEqual([]);
  });
});

describe("summaryParts", () => {
  test("splits off the TL;DR line", () => {
    expect(summaryParts("\nTL;DR: done.\n\n## What\n- x")).toEqual({ tldr: "TL;DR: done.", rest: "\n## What\n- x" });
    expect(summaryParts("TL;DR: done.")).toEqual({ tldr: "TL;DR: done.", rest: "" });
    expect(summaryParts("## What\nTL;DR: later")).toEqual({ tldr: "", rest: "## What\nTL;DR: later" });
  });
});

test("deleting an insight is asked about first, Cancel the default", () => {
  expect(deleteInsightConfirm("summary")).toEqual({
    message: "Delete the summary? Generating it again calls the model.",
    confirmLabel: "Delete",
    cancelIsDefault: true,
  });
  expect(deleteInsightConfirm("learnings").message).toBe("Delete the learnings? Generating it again calls the model.");
});
