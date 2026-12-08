import { describe, expect, test } from "bun:test";
import type { Artifact } from "../mygo.ts";
import {
  contentsOf,
  type Details,
  type DetailsEvent,
  headingAt,
  nextDetails,
  shortAddress,
  sizeLine,
  typeLine,
  VIEW_WIDTHS,
} from "./artifactViewer.ts";
import { parseMarkdown } from "./markdown/parse.ts";

const artifact = (more: Partial<Artifact>): Artifact => ({
  id: "report",
  title: "Report",
  description: "",
  tags: [],
  kind: "html",
  entry: "index.html",
  source: "file",
  originName: "report.html",
  size: 2048,
  files: 1,
  createdAt: 0,
  updatedAt: 0,
  ...more,
});

test("the three widths of the frame and their tooltips", () => {
  expect(VIEW_WIDTHS).toEqual([
    ["fit", "Fit", "Fit to window"],
    ["768", "768", "768 px wide"],
    ["390", "390", "390 px wide"],
  ]);
});

test("type and size lines", () => {
  expect(typeLine(artifact({}))).toBe("HTML · index.html");
  expect(typeLine(artifact({ kind: "md", entry: "index.md" }))).toBe("Markdown · index.md");
  expect(typeLine(artifact({ kind: "tsx", entry: "index.jsx" }))).toBe("React (TSX) · index.jsx");
  expect(sizeLine(artifact({}))).toBe("2.0 KB · 1 file");
  expect(sizeLine(artifact({ size: 3 * 1024 * 1024, files: 12 }))).toBe("3.0 MB · 12 files");
});

test("an address is cut at 200 characters, none split", () => {
  const short = "https://example.invalid/" + "a".repeat(176);
  expect(short).toHaveLength(200);
  expect(shortAddress(short)).toBe(short);
  expect(shortAddress(short + "b")).toBe(short + "…");
  expect(shortAddress("x".repeat(199) + "😀😀")).toBe("x".repeat(199) + "😀…");
});

describe("the details", () => {
  const after = (...events: DetailsEvent[]) => events.reduce<Details>(nextDetails, "closed");
  const enter: DetailsEvent = { type: "enter" };
  const leave: DetailsEvent = { type: "leave", held: false };
  const held: DetailsEvent = { type: "leave", held: true };
  const click: DetailsEvent = { type: "click" };
  const dismiss: DetailsEvent = { type: "dismiss" };

  test("open on hover or focus and close when both are gone", () => {
    expect(after(enter)).toBe("peek");
    expect(after(enter, leave)).toBe("closed");
    expect(after(enter, held)).toBe("peek");
    expect(after(enter, enter, held, leave)).toBe("closed");
  });

  test("stay open when clicked, until clicked again or dismissed", () => {
    expect(after(enter, click)).toBe("pinned");
    expect(after(click)).toBe("pinned");
    expect(after(click, leave, enter, leave)).toBe("pinned");
    expect(after(click, click)).toBe("closed");
    expect(after(click, dismiss)).toBe("closed");
    expect(after(enter, dismiss)).toBe("closed");
  });
});

describe("contents", () => {
  test("lists headings of levels 1 to 3 with their ids", () => {
    const { headings } = parseMarkdown("# A\n## B\n### C\n#### D\n###### E\n## B");
    expect(contentsOf(headings)).toEqual([
      { level: 1, id: "h-a", text: "A" },
      { level: 2, id: "h-b", text: "B" },
      { level: 3, id: "h-c", text: "C" },
      { level: 2, id: "h-b-1", text: "B" },
    ]);
    expect(contentsOf(parseMarkdown("text\n#### only deep").headings)).toEqual([]);
  });

  test("the heading read now is the last at or above the line", () => {
    const tops = [-500, -100, 90, 104, 400, 900];
    const at = (limit: number, list = tops) => headingAt(list.length, (i) => list[i]!, limit);
    expect(at(104)).toBe(3);
    expect(at(103)).toBe(2);
    expect(at(2000)).toBe(5);
    expect(at(-500)).toBe(0);
    // Above the first heading, the first.
    expect(at(-900)).toBe(0);
    expect(at(0, [])).toBe(-1);
    expect(at(0, [50])).toBe(0);
    for (let limit = -600; limit < 1000; limit += 7) {
      const slow = Math.max(0, tops.filter((top) => top <= limit).length - 1);
      expect([limit, at(limit)]).toEqual([limit, slow]);
    }
  });
});
