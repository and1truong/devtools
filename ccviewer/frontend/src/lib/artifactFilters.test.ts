import { describe, expect, test } from "bun:test";
import type { Artifact, ArtifactTag } from "../mygo.ts";
import {
  cardDate,
  cardTags,
  filterArtifacts,
  findChoices,
  isFiltered,
  itemPath,
  resultLine,
  rowChoices,
  selectedTags,
  sortArtifacts,
  tagChoices,
  toggleTag,
} from "./artifactFilters.ts";

function artifact(id: string, fields: Partial<Artifact> = {}): Artifact {
  return {
    id,
    title: `Title ${id}`,
    description: "",
    tags: [],
    kind: "html",
    entry: "index.html",
    source: "file",
    originName: `${id}.html`,
    size: 1,
    files: 1,
    createdAt: 0,
    updatedAt: 0,
    ...fields,
  };
}

const list = [
  artifact("bao-cao", { title: "Báo cáo quý".normalize("NFD"), tags: ["báo", "q3"], createdAt: 30 }),
  artifact("chart", { title: "apple chart", description: "Doanh thu Đà Nẵng", tags: ["q3"], createdAt: 10 }),
  artifact("notes", { title: "Zebra notes", tags: ["bao"], createdAt: 20 }),
];

const ids = (found: readonly Artifact[]) => found.map((a) => a.id).join(" ");

describe("filterArtifacts", () => {
  const found = (search: string, tags: string[] = []) => ids(filterArtifacts(list, search, tags));

  test("searches title, description, tags and id, ignoring case", () => {
    expect(found("APPLE")).toBe("chart");
    expect(found("doanh thu")).toBe("chart");
    expect(found("q3")).toBe("bao-cao chart");
    expect(found("-cao")).toBe("bao-cao");
    expect(found("zzz")).toBe("");
    expect(found("")).toBe("bao-cao chart notes");
  });

  test("sets accents aside on both sides", () => {
    expect(found("bao cao")).toBe("bao-cao");
    expect(found("BÁO CÁO".normalize("NFC"))).toBe("bao-cao");
    expect(found("da nang")).toBe("chart");
    // The tag "bao" of one and "báo" of the other.
    expect(found("báo")).toBe("bao-cao notes");
  });

  test("wants every selected tag", () => {
    expect(found("", ["q3"])).toBe("bao-cao chart");
    expect(found("", ["q3", "báo"])).toBe("bao-cao");
    expect(found("", ["q3", "bao"])).toBe("");
    expect(found("apple", ["q3"])).toBe("chart");
    expect(found("zebra", ["q3"])).toBe("");
  });

  test("compares tags composed, and keeps their accents", () => {
    expect(found("", ["báo".normalize("NFD")])).toBe("bao-cao");
    expect(found("", ["BÁO"])).toBe("bao-cao");
    expect(found("", ["bao"])).toBe("notes");
  });
});

describe("selection", () => {
  test("has each tag once, however written", () => {
    expect(selectedTags(["báo", "", "q3", "BÁO".normalize("NFD"), "q3"])).toEqual(["báo", "q3"]);
  });

  test("toggles a tag", () => {
    expect(toggleTag([], "q3")).toEqual(["q3"]);
    expect(toggleTag(["q3"], "báo")).toEqual(["q3", "báo"]);
    expect(toggleTag(["báo".normalize("NFD"), "q3"], "báo".normalize("NFC"))).toEqual(["q3"]);
  });

  test("a search or a tag filters", () => {
    expect(isFiltered("", [])).toBe(false);
    expect(isFiltered("a", [])).toBe(true);
    expect(isFiltered("", ["a"])).toBe(true);
  });

  test("spaces alone are no search", () => {
    for (const search of [" ", "   ", "\t\u00a0"]) {
      expect(isFiltered(search, [])).toBe(false);
      expect(filterArtifacts(list, search, [])).toEqual(list);
      expect(resultLine(3, 3, search, [])).toBe("3 artifacts");
    }
    expect(isFiltered(" a ", [])).toBe(true);
  });
});

describe("sortArtifacts", () => {
  test("newest, oldest and title", () => {
    expect(ids(sortArtifacts(list, "newest"))).toBe("bao-cao notes chart");
    expect(ids(sortArtifacts(list, "oldest"))).toBe("chart notes bao-cao");
    expect(ids(sortArtifacts(list, "title"))).toBe("chart bao-cao notes");
  });

  test("ties go by id, and the list given stays", () => {
    const same = [artifact("b"), artifact("a")];
    for (const sort of ["newest", "oldest"] as const) expect(ids(sortArtifacts(same, sort))).toBe("a b");
    expect(ids(same)).toBe("b a");
  });
});

describe("tag row", () => {
  // As the backend orders them: the most used first.
  const tags: ArtifactTag[] = Array.from({ length: 12 }, (_, i) => ({ name: `t${i}`, count: 20 - i }));
  const names = (selected: string[], all = tags) => rowChoices(tagChoices(all, selected)).map((c) => c.name + (c.selected ? "*" : ""));

  test("shows the 7 most used", () => {
    expect(names([])).toEqual(["t0", "t1", "t2", "t3", "t4", "t5", "t6"]);
  });

  test("adds the selected to the 7 most used others", () => {
    expect(names(["t11"])).toEqual(["t0", "t1", "t2", "t3", "t4", "t5", "t6", "t11*"]);
    expect(names(["t0"])).toEqual(["t0*", "t1", "t2", "t3", "t4", "t5", "t6", "t7"]);
  });

  test("never shows more than 10, the selected before the others", () => {
    expect(names(["t7", "t8", "t9", "t10", "t11"])).toEqual(["t0", "t1", "t2", "t3", "t4", "t7*", "t8*", "t9*", "t10*", "t11*"]);
    expect(names(tags.map((t) => t.name))).toHaveLength(10);
  });

  test("keeps a selected tag that no artifact has, with 0", () => {
    expect(tagChoices([{ name: "a", count: 1 }], ["gone"])).toEqual([
      { name: "a", count: 1, selected: false },
      { name: "gone", count: 0, selected: true },
    ]);
    expect(tagChoices([{ name: "báo", count: 2 }], ["BÁO".normalize("NFD")])).toEqual([{ name: "báo", count: 2, selected: true }]);
  });

  test("the popover filters by name, accents aside", () => {
    const choices = tagChoices(
      [
        { name: "đà-nẵng", count: 2 },
        { name: "draft", count: 1 },
      ],
      [],
    );
    expect(findChoices(choices, " Da N").map((c) => c.name)).toEqual([]);
    expect(findChoices(choices, "da-n").map((c) => c.name)).toEqual(["đà-nẵng"]);
    expect(findChoices(choices, "d").map((c) => c.name)).toEqual(["đà-nẵng", "draft"]);
    expect(findChoices(choices, "")).toHaveLength(2);
  });
});

describe("resultLine", () => {
  test("counts all, or those shown of all", () => {
    expect(resultLine(0, 0, "", [])).toBe("0 artifacts");
    expect(resultLine(1, 1, "", [])).toBe("1 artifact");
    expect(resultLine(7, 7, "", [])).toBe("7 artifacts");
    expect(resultLine(2, 7, "x", [])).toBe("2 of 7 artifacts");
    expect(resultLine(7, 7, "x", [])).toBe("7 of 7 artifacts");
    expect(resultLine(0, 1, "x", [])).toBe("0 of 1 artifact");
  });

  test("names the selected tags", () => {
    expect(resultLine(2, 7, "", ["q3"])).toBe("2 of 7 artifacts tagged q3");
    expect(resultLine(1, 7, "x", ["q3", "báo", "z"])).toBe("1 of 7 artifacts tagged q3 and báo and z");
  });
});

describe("card texts", () => {
  test("a grid card shows 3 tags and how many more, a row all", () => {
    expect(cardTags(["a", "b", "c", "d", "e"], "grid")).toEqual({ shown: ["a", "b", "c"], more: 2 });
    expect(cardTags(["a", "b", "c"], "grid")).toEqual({ shown: ["a", "b", "c"], more: 0 });
    expect(cardTags(["a", "b", "c", "d"], "list")).toEqual({ shown: ["a", "b", "c", "d"], more: 0 });
  });

  test("dates are en-US, in local time", () => {
    expect(cardDate(new Date(2026, 2, 3, 23, 59).getTime())).toBe("Mar 3, 2026");
    expect(cardDate(new Date(2025, 11, 31, 0, 0).getTime())).toBe("Dec 31, 2025");
  });

  test("paths take the separator of the system", () => {
    expect(itemPath("/data/artifacts/items", "a-b", "index.html")).toBe("/data/artifacts/items/a-b/index.html");
    expect(itemPath("/data/items", "a")).toBe("/data/items/a");
    expect(itemPath("C:\\data\\items", "a", "index.md")).toBe("C:\\data\\items\\a\\index.md");
  });
});
