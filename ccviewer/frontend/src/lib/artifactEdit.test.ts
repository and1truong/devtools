// Accented text is written with escapes where its form matters, so that no
// editor can change it.

import { describe, expect, test } from "bun:test";
import type { Artifact } from "../mygo.ts";
import {
  addTags,
  clipChars,
  createdTime,
  editPatch,
  fileSize,
  formOf,
  isDirty,
  normalizeTag,
  pendingEdit,
  tagSuggestions,
  withDraft,
} from "./artifactEdit.ts";

describe("normalizeTag", () => {
  // The cases of TestCleanTags and TestCleanTagsUnicode, in
  // internal/artifacts/validate_test.go.
  test("as the app stores a tag", () => {
    const cases: [string, string][] = [
      ["Q3 Report", "q3-report"],
      ["  --c++--  ", "c"],
      ["Đà Nẵng", "đà-nẵng"],
      ["snake_case", "snakecase"],
      ["a - - b", "a-b"],
      ["", ""],
      ["!!!", ""],
      ["-", ""],
      ["日本 ٣", "日本-٣"],
      ["tab\tand\nline", "tab-and-line"],
      ["a.b", "ab"],
    ];
    for (const [typed, stored] of cases) expect([typed, normalizeTag(typed)]).toEqual([typed, stored]);
  });

  test("keeps accents and composes them", () => {
    const cases: [string, string][] = [
      ["báo", "báo"],
      ["Báo", "báo"],
      ["BÁO", "báo"],
      ["Đổi tên", "đổi-tên"],
      ["q̌", "q̌"],
      ["हिन्दी", "हिन्दी"],
      ["́x", "x"],
      ["y!́z", "yz"],
      ["-̂", ""],
      ["İstanbul", "istanbul"],
    ];
    for (const [typed, stored] of cases) {
      expect([typed, normalizeTag(typed)]).toEqual([typed, stored]);
      expect(normalizeTag(stored)).toBe(stored);
    }
  });
});

describe("addTags", () => {
  test("adds normalized tags, once each", () => {
    expect(addTags(["a"], ["B c", "A", "!!", "b-c"])).toEqual({ tags: ["a", "b-c"], full: false });
    expect(addTags(["báo"], ["Báo"])).toEqual({ tags: ["báo"], full: false });
  });

  test("cuts a tag at 40 characters", () => {
    expect(addTags([], ["é".repeat(41)]).tags).toEqual(["é".repeat(40)]);
    expect(clipChars("𝒶𝒷𝒸", 2)).toBe("𝒶𝒷");
  });

  test("takes at most 30", () => {
    const thirty = Array.from({ length: 30 }, (_, i) => `t${i}`);
    expect(addTags(thirty, ["more"])).toEqual({ tags: thirty, full: true });
    expect(addTags(thirty, ["t0"])).toEqual({ tags: thirty, full: false });
    expect(addTags(thirty.slice(1), ["x", "y"])).toEqual({ tags: [...thirty.slice(1), "x"], full: true });
  });
});

describe("withDraft", () => {
  const thirty = Array.from({ length: 30 }, (_, i) => `t${i}`);

  test("adds what is typed, as Enter would", () => {
    expect(withDraft(["a"], " Q3 Report ")).toEqual({ tags: ["a", "q3-report"], error: "" });
    expect(withDraft([], "Báo".normalize("NFD"))).toEqual({ tags: ["báo"], error: "" });
    expect(withDraft([], "é".repeat(41))).toEqual({ tags: ["é".repeat(40)], error: "" });
    expect(withDraft(thirty.slice(1), "x")).toEqual({ tags: [...thirty.slice(1), "x"], error: "" });
  });

  test("changes nothing for an empty input or a tag there is", () => {
    expect(withDraft(["a"], "")).toEqual({ tags: ["a"], error: "" });
    expect(withDraft(["a"], "   ")).toEqual({ tags: ["a"], error: "" });
    expect(withDraft(["a"], "A")).toEqual({ tags: ["a"], error: "" });
    // Also with no room left.
    expect(withDraft(thirty, "T0")).toEqual({ tags: thirty, error: "" });
  });

  test("says why a tag cannot be added, rather than dropping it", () => {
    expect(withDraft(["a"], " !!! ")).toEqual({ tags: ["a"], error: 'tag "!!!" has no letters or digits' });
    expect(withDraft([], "-")).toEqual({ tags: [], error: 'tag "-" has no letters or digits' });
    expect(withDraft(thirty, "more")).toEqual({ tags: thirty, error: "At most 30 tags" });
  });

  test("leaves the list given as it was", () => {
    const tags = ["a"];
    withDraft(tags, "b");
    expect(tags).toEqual(["a"]);
  });
});

describe("tagSuggestions", () => {
  const existing = [
    { name: "q3-report", count: 3 },
    { name: "báo-cáo", count: 2 },
    { name: "draft", count: 1 },
  ];
  const labels = (typed: string, chosen: string[] = []) => tagSuggestions(existing, chosen, typed).map((s) => s.label);

  test("lists the existing tags that hold the text, then offers to create it", () => {
    expect(labels("Q3 Rep")).toEqual(["q3-report", "Create q3-rep"]);
    expect(labels("bao")).toEqual(["báo-cáo", "Create bao"]);
    expect(labels("new one")).toEqual(["Create new-one"]);
  });

  test("offers no creation of a tag there is", () => {
    expect(labels("DRAFT")).toEqual(["draft"]);
    expect(labels("báo cáo".normalize("NFD"))).toEqual(["báo-cáo"]);
    expect(labels("draft", ["draft"])).toEqual([]);
  });

  test("leaves out the chosen ones", () => {
    expect(labels("", ["draft"])).toEqual(["q3-report", "báo-cáo"]);
    expect(labels("!!")).toEqual([]);
  });

  test("gives the tag a suggestion adds", () => {
    expect(tagSuggestions(existing, [], "x y")).toEqual([{ tag: "x-y", label: "Create x-y" }]);
  });
});

describe("editPatch", () => {
  const artifact: Artifact = {
    id: "a",
    title: "Title",
    description: "one\ntwo",
    tags: ["báo", "q3"],
    kind: "html",
    entry: "index.html",
    source: "file",
    originName: "a.html",
    size: 1,
    files: 1,
    createdAt: 1,
    updatedAt: 1,
  };
  const patch = (change: Partial<ReturnType<typeof formOf>>) => editPatch(artifact, { ...formOf(artifact), ...change });

  test("is empty for what the app would store the same", () => {
    expect(patch({})).toEqual({});
    expect(patch({ title: " Title " })).toEqual({});
    expect(patch({ description: "one\r\ntwo\n" })).toEqual({});
    expect(patch({ tags: ["q3", "báo"] })).toEqual({});
    expect(isDirty(patch({}))).toBe(false);
  });

  test("holds the changed fields only", () => {
    expect(patch({ title: " New " })).toEqual({ title: "New" });
    expect(patch({ title: "  " })).toEqual({ title: "" });
    expect(patch({ description: "" })).toEqual({ description: "" });
    expect(patch({ tags: ["q3"] })).toEqual({ tags: ["q3"] });
    expect(isDirty(patch({ tags: [] }))).toBe(true);
  });

  const pending = (draft: string, change: Partial<ReturnType<typeof formOf>> = {}) =>
    pendingEdit(artifact, { ...formOf(artifact), ...change }, draft);

  test("counts the tag typed and not confirmed", () => {
    expect(pending("New")).toEqual({ patch: { tags: ["báo", "q3", "new"] }, tagError: "", dirty: true });
    expect(pending("x", { tags: [] })).toEqual({ patch: { tags: ["x"] }, tagError: "", dirty: true });
    // The only tag taken off and typed again: nothing to save.
    expect(pending("q3", { tags: ["báo"] })).toEqual({ patch: {}, tagError: "", dirty: false });
    expect(pending("Q3")).toEqual({ patch: {}, tagError: "", dirty: false });
    expect(pending("  ")).toEqual({ patch: {}, tagError: "", dirty: false });
  });

  test("a tag that cannot be added is something unsaved", () => {
    expect(pending("??")).toEqual({ patch: {}, tagError: 'tag "??" has no letters or digits', dirty: true });
    const thirty = Array.from({ length: 30 }, (_, i) => `t${i}`);
    expect(pending("more", { tags: thirty })).toEqual({ patch: { tags: thirty }, tagError: "At most 30 tags", dirty: true });
  });

  test("the form is a copy of the artifact's tags", () => {
    const form = formOf(artifact);
    form.tags.push("x");
    expect(artifact.tags).toHaveLength(2);
  });
});

describe("read-only block", () => {
  test("sizes are 1024-based, with one decimal", () => {
    expect(fileSize(0)).toBe("0.0 KB");
    expect(fileSize(512)).toBe("0.5 KB");
    expect(fileSize(1536)).toBe("1.5 KB");
    expect(fileSize(1024 * 1024 - 1)).toBe("1.0 MB");
    expect(fileSize(1024 * 1024 * 1.25)).toBe("1.3 MB");
    expect(fileSize(200 * 1024 * 1024)).toBe("200.0 MB");
  });

  test("the created time is local, to the minute", () => {
    expect(createdTime(new Date(2026, 0, 5, 7, 4, 59).getTime())).toBe("2026-01-05 07:04");
  });
});
