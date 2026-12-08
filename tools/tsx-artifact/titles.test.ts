import { describe, expect, test } from "bun:test";

import table from "../../ccviewer/testdata/tsx-titles.json";
import { chooseTitle, cleanTitle, contentTitle } from "./titles";

describe("the table shared with the Go code", () => {
  test("is there", () => {
    expect(table.length).toBeGreaterThan(20);
    // The two decomposed (NFD) cases.
    expect(table.filter((c) => c.source.includes("́")).length).toBe(2);
  });

  test.each(table)("$name", ({ source, title }) => {
    expect(contentTitle(source)).toBe(title);
  });
});

describe("cleaning", () => {
  test("control characters are spaces, white space is collapsed", () => {
    expect(cleanTitle(" a\u0000b\u0007\t\r\nc 　d ")).toBe("a b c d");
    // Not white space to Go, so not here either.
    expect(cleanTitle("a﻿b")).toBe("a﻿b");
  });

  test("200 characters, not code units", () => {
    expect(Array.from(cleanTitle("\u{1F4CA}".repeat(250))).length).toBe(200);
    expect(cleanTitle(`${"a".repeat(199)} b`)).toBe("a".repeat(199));
  });
});

test("only the first 1 MiB is read", () => {
  const filler = `// ${"x".repeat(1 << 20)}\n`;
  expect(contentTitle(`${filler}export default function TooFar() {}\n`)).toBe("");
});

describe("the priority", () => {
  const source = "// @title From Comment\nexport default function FromExport() {}\n";
  const named = "export default function FromExport() {}\n";

  test.each([
    [{ title: " Asked  For ", source, name: "folder" }, "Asked For"],
    [{ source, name: "folder" }, "From Comment"],
    [{ source: named, name: "folder" }, "From Export"],
    [{ source: "export default function App() {}", name: "sales-report.tsx" }, "sales-report"],
    [{ source: "", name: "Q3 numbers" }, "Q3 numbers"],
    [{ source: "", name: "v1.2" }, "v1.2"],
    [{ source: "", name: "index.tsx" }, "TSX artifact"],
    [{ title: "  ", source: "", name: "" }, "TSX artifact"],
  ])("%j", (input, want) => {
    expect(chooseTitle(input)).toBe(want);
  });
});
