import { describe, expect, test } from "bun:test";
import type { Row } from "../mygo.ts";
import { parseRoute, sessionsPath } from "./router.ts";
import {
  activeDays,
  ALL_WEEKS,
  displayName,
  type Filters,
  filtersFromQuery,
  filterSessions,
  groupSessions,
  openByDefault,
  projectOptions,
  projectRename,
  queryFromFilters,
  recentCount,
  searchSessions,
  subagentLabel,
  subtitle,
  summaryNotes,
  tagOptions,
  visibleSessions,
  weekKeyAt,
  weekOptions,
} from "./sessionFilters.ts";

// A time without a zone is local time, which the weeks are those of.
const at = (iso: string) => Date.parse(iso);
// A Wednesday of 2026-W11.
const NOW = at("2026-03-11T12:00:00");
const CURRENT = "2026-W11";

function row(id: string, lastActive: string, fields: Partial<Row> = {}): Row {
  return {
    file: `p/${id}.jsonl`,
    id,
    name: "",
    title: `title ${id}`,
    cwd: "/Users/demo/work/garden",
    project: "garden",
    projectDerived: true,
    projectKnown: true,
    tags: [],
    model: "m",
    msgs: 2,
    cost: 0,
    costSub: 0,
    unknownPrice: false,
    started: at(lastActive),
    lastActive: at(lastActive),
    fileMod: at(lastActive),
    size: 1,
    subagents: 0,
    tldr: "",
    summaryStale: false,
    hasSummary: false,
    suggestionPending: false,
    ...fields,
  };
}

// Newest first, as the backend returns them.
const rows = [
  row("a", "2026-03-10T08:00:00", { name: "Alpha", tags: ["bug", "wip"] }),
  row("b", "2026-03-09T00:00:00", { project: "Shed", projectDerived: false, tags: ["bug"] }),
  row("c", "2026-03-08T23:00:00", { project: "shed", projectDerived: false }),
  row("d", "2026-02-12T10:00:00", { project: "", projectDerived: false }),
  row("e", "2026-02-10T10:00:00", { name: "Echo" }),
  row("f", "2025-12-29T10:00:00"), // ISO year 2026
  row("g", "2025-12-28T10:00:00"), // ISO year 2025
];

const ids = (list: Row[]) => list.map((r) => r.id).join("");
const filters = (fields: Partial<Filters> = {}): Filters => ({ week: ALL_WEEKS, named: false, project: "", tag: "", ...fields });

describe("filters and the URL", () => {
  test("no query means the current week and nothing else", () => {
    expect(filtersFromQuery({}, NOW)).toEqual({ week: CURRENT, named: false, project: "", tag: "" });
    expect(weekKeyAt(NOW)).toBe(CURRENT);
  });

  test("defaults are not written", () => {
    expect(queryFromFilters(filtersFromQuery({}, NOW), NOW)).toEqual({});
    expect(queryFromFilters(filtersFromQuery({ week: CURRENT }, NOW), NOW)).toEqual({});
  });

  test("everything set is written, and read back from the address", () => {
    for (const wanted of [
      filters(),
      filters({ week: "2026-W07", named: true, project: "My Project", tag: "bug" }),
      filters({ week: CURRENT, project: "a&b=c ?#" }),
    ]) {
      const url = new URL(sessionsPath("claude", queryFromFilters(wanted, NOW)), "http://app.invalid");
      const { route } = parseRoute(url.pathname, url.search);
      expect(route.page).toBe("sessions");
      if (route.page === "sessions") expect(filtersFromQuery(route.query, NOW)).toEqual(wanted);
    }
    expect(sessionsPath("claude", queryFromFilters(filters({ named: true }), NOW))).toBe("/?week=all&show=named");
  });
});

describe("filterSessions", () => {
  test("by week, in local time", () => {
    expect(ids(filterSessions(rows, filters({ week: CURRENT })))).toBe("ab");
    expect(ids(filterSessions(rows, filters({ week: "2026-W10" })))).toBe("c");
    expect(ids(filterSessions(rows, filters()))).toBe("abcdefg");
  });

  test("by name given, project and tag, together", () => {
    expect(ids(filterSessions(rows, filters({ named: true })))).toBe("ae");
    expect(ids(filterSessions(rows, filters({ project: "SHED" })))).toBe("bc");
    expect(ids(filterSessions(rows, filters({ tag: "Bug" })))).toBe("ab");
    expect(ids(filterSessions(rows, filters({ tag: "bug", project: "garden" })))).toBe("a");
    expect(ids(filterSessions(rows, filters({ project: "nothing" })))).toBe("");
  });
});

describe("searchSessions", () => {
  const found = (text: string) => ids(searchSessions(rows, text));

  test("looks at name, title, cwd, id, project and tags, ignoring case", () => {
    expect(found("ALPH")).toBe("a");
    expect(found("title c")).toBe("c");
    expect(found("WORK/GARD")).toBe("abcdefg");
    expect(found("d")).toContain("d");
    expect(found("shed")).toBe("bc");
    expect(found("wip")).toBe("a");
    expect(found("zzz")).toBe("");
    expect(found("")).toBe("abcdefg");
  });

  test("matches accented text however it is composed", () => {
    const list = [row("v", "2026-03-10T08:00:00", { title: "Đổi tên".normalize("NFD") })];
    expect(searchSessions(list, "đổi".normalize("NFC"))).toHaveLength(1);
  });

  test("sets accents aside on both sides", () => {
    const list = [row("v", "2026-03-10T08:00:00", { title: "Báo cáo đường", tags: ["quý"] })];
    for (const text of ["bao cao", "DUONG", "quy", "báo", "đưòng".normalize("NFD")]) {
      expect([text, searchSessions(list, text).length]).toEqual([text, 1]);
    }
  });
});

describe("tags are compared composed", () => {
  const list = [
    row("v", "2026-03-10T08:00:00", { tags: ["báo".normalize("NFC")] }),
    row("w", "2026-03-10T08:00:00", { tags: ["bao"] }),
  ];

  test("by the filter, which keeps accents", () => {
    expect(ids(filterSessions(list, filters({ tag: "BÁO".normalize("NFD") })))).toBe("v");
    expect(ids(filterSessions(list, filters({ tag: "bao" })))).toBe("w");
  });

  test("by the chips of the filter bar", () => {
    expect(tagOptions(list, "báo".normalize("NFD"))).toEqual([
      { name: "bao", count: 1, selected: false },
      { name: "báo".normalize("NFC"), count: 1, selected: true },
    ]);
  });
});

describe("visibleSessions", () => {
  const found = (text: string, fields: Partial<Filters> = {}) =>
    ids(visibleSessions(rows, filters({ week: CURRENT, ...fields }), text));

  test("without a search the week filter holds", () => {
    expect(found("")).toBe("ab");
    expect(found("", { week: "2026-W10" })).toBe("c");
  });

  test("a search looks in every week", () => {
    expect(found("shed")).toBe("bc");
    expect(found("title g")).toBe("g");
    expect(found("zzz")).toBe("");
  });

  test("spaces alone are no search: the week filter holds", () => {
    for (const text of [" ", "    ", "\t\u00a0"]) {
      expect(found(text)).toBe("ab");
      expect(searchSessions(rows, text)).toHaveLength(rows.length);
    }
    // Spaces around a text are part of it, as before.
    expect(found(" c ")).toBe("");
  });

  test("the other filters still hold", () => {
    expect(found("title", { named: true })).toBe("ae");
    expect(found("title", { project: "shed" })).toBe("bc");
    expect(found("shed", { tag: "bug" })).toBe("b");
  });
});

describe("weekOptions", () => {
  const brief = (selected: string, list = rows) =>
    weekOptions(list, selected, NOW).map((o) => `${o.key}:${o.count}${o.picked ? " picked" : ""}`);

  test("lists the current week and those with activity in the last 28 days", () => {
    // NOW - 28 days is 2026-02-11 12:00: d is inside, e is not, but both count
    // in their week.
    expect(brief(CURRENT)).toEqual(["2026-W11:2", "2026-W10:1", "2026-W07:2"]);
  });

  test("keeps the current week without sessions", () => {
    expect(brief(CURRENT, [])).toEqual(["2026-W11:0"]);
    expect(brief(ALL_WEEKS, [])).toEqual(["2026-W11:0"]);
  });

  test("adds a row for a picked week outside the list only", () => {
    expect(brief("2026-W01")).toEqual(["2026-W11:2", "2026-W10:1", "2026-W07:2", "2026-W01:1 picked"]);
    expect(brief("2024-W05").at(-1)).toBe("2024-W05:0 picked");
    expect(brief("2026-W07")).not.toContain("2026-W07:2 picked");
  });
});

describe("projectOptions", () => {
  const brief = (registered: string[], selected = "") =>
    projectOptions(rows, registered, selected).map(
      (o) => `${o.name}:${o.count}${o.registered ? " registered" : ""}${o.selected ? " selected" : ""}`,
    );

  test("counts all sessions, the most used first, one row whatever the case", () => {
    expect(brief([])).toEqual(["garden:4", "Shed:2 registered"]);
  });

  test("lists registered projects without sessions, equal counts by name", () => {
    expect(brief(["zeta", "Barn", "SHED"])).toEqual(["garden:4", "Shed:2 registered", "Barn:0 registered", "zeta:0 registered"]);
  });

  test("marks the filtered one, listing it with 0 if there is none", () => {
    expect(brief([], "shed")).toEqual(["garden:4", "Shed:2 registered selected"]);
    expect(brief([], "gone")).toEqual(["garden:4", "Shed:2 registered", "gone:0 selected"]);
  });
});

describe("tagOptions", () => {
  test("sorts as the projects, and lists the filtered one", () => {
    expect(tagOptions(rows, "")).toEqual([
      { name: "bug", count: 2, selected: false },
      { name: "wip", count: 1, selected: false },
    ]);
    expect(tagOptions(rows, "WIP")[1]?.selected).toBe(true);
    expect(tagOptions(rows, "old").at(-1)).toEqual({ name: "old", count: 0, selected: true });
  });
});

describe("projectRename", () => {
  const projects = ["Garden", "Shed"];

  test("does nothing for an empty or unchanged name", () => {
    for (const input of ["", "   ", "Garden", " Garden "]) {
      expect(projectRename("Garden", input, projects)).toEqual({ kind: "none" });
    }
  });

  test("renames, also to another case of the same name", () => {
    expect(projectRename("Garden", " Yard ", projects)).toEqual({ kind: "rename", to: "Yard" });
    expect(projectRename("Garden", "garden", projects)).toEqual({ kind: "rename", to: "garden" });
  });

  test("merges into another project of that name", () => {
    expect(projectRename("Garden", "sHeD", projects)).toEqual({ kind: "merge", into: "Shed" });
  });
});

describe("calendar dots", () => {
  test("are the local days of the last activity", () => {
    expect([...activeDays(rows.slice(0, 3))]).toEqual(["2026-03-10", "2026-03-09", "2026-03-08"]);
  });
});

describe("subtitle", () => {
  test("counts all sessions and those of the last 7 days", () => {
    expect(recentCount(rows, NOW)).toBe(3);
    expect(subtitle(rows, NOW)).toBe("7 sessions · 3 in the last 7 days");
    expect(subtitle([], NOW)).toBe("0 sessions · 0 in the last 7 days");
  });
});

describe("grouping", () => {
  const groups = groupSessions(rows);

  test("is by ISO year, then week, in the order given", () => {
    expect(groups.map((y) => [y.year, y.count, y.weeks.map((w) => `${w.key}=${ids(w.rows)}`)])).toEqual([
      [2026, 6, ["2026-W11=ab", "2026-W10=c", "2026-W07=de", "2026-W01=f"]],
      [2025, 1, ["2025-W52=g"]],
    ]);
  });

  test("opens the filtered week and its year", () => {
    expect([...openByDefault(groups, "2025-W52")]).toEqual(["year:2025", "week:2025-W52"]);
  });

  test("else opens the newest year and the week of the newest session", () => {
    expect([...openByDefault(groups, ALL_WEEKS)]).toEqual(["year:2026", "week:2026-W11"]);
    expect([...openByDefault([], ALL_WEEKS)]).toEqual([]);
  });
});

describe("row texts", () => {
  test("shows the name, then the title, then (empty)", () => {
    expect(displayName({ name: "n", title: "t" })).toBe("n");
    expect(displayName({ name: "", title: "t" })).toBe("t");
    expect(displayName({ name: "", title: "" })).toBe("(empty)");
  });

  test("counts sub-agents", () => {
    expect(subagentLabel(1)).toBe("1 subagent");
    expect(subagentLabel(3)).toBe("3 subagents");
  });

  test("notes an outdated summary and a pending suggestion", () => {
    const notes = (tldr: string, summaryStale: boolean, suggestionPending: boolean) =>
      summaryNotes({ tldr, summaryStale, suggestionPending });
    expect(notes("x", false, false)).toBe("");
    expect(notes("x", true, false)).toBe(" · outdated");
    expect(notes("x", false, true)).toBe(" · ◇ suggestions");
    expect(notes("x", true, true)).toBe(" · outdated · ◇ suggestions");
    expect(notes("", true, true)).toBe("outdated · ◇ suggestions");
    expect(notes("", false, true)).toBe("◇ suggestions");
  });
});
