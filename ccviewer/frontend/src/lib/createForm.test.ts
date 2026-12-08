import { describe, expect, test } from "bun:test";
import type { ArtifactInspection } from "../mygo.ts";
import {
  autofill,
  createFailure,
  detected,
  emptyTitle,
  footerHint,
  importWarnings,
  inspectFailure,
  otherFiles,
  summaryLine,
  treeRows,
} from "./createForm.ts";

const inspection = (over: Partial<ArtifactInspection> = {}): ArtifactInspection => ({
  source: "file",
  name: "a.tsx",
  kind: "tsx",
  entry: "index.tsx",
  files: ["index.tsx"],
  fileCount: 1,
  size: 2048,
  notes: [],
  sources: [],
  sourcesOmitted: false,
  title: "",
  previewHTML: "",
  tsxHead: "",
  ...over,
});

describe("the title", () => {
  test("is filled in until the user edits it", () => {
    let title = autofill(emptyTitle, "From the file");
    expect(title).toEqual({ text: "From the file", edited: false });
    title = autofill(title, "From another");
    expect(title.text).toBe("From another");
    // Nothing chosen: what was filled in goes.
    expect(autofill(title, "").text).toBe("");
    for (const typed of ["Mine", ""]) {
      expect(autofill({ text: typed, edited: true }, "From a third").text).toBe(typed);
    }
  });

  test("the footer says what is missing", () => {
    expect(footerHint(false, "")).toBe("Choose a file, folder or zip to continue");
    expect(footerHint(false, "x")).toBe("Choose a file, folder or zip to continue");
    expect(footerHint(true, "  ")).toBe("Add a title to continue");
    expect(footerHint(true, "x")).toBe("");
  });
});

describe("the chosen upload", () => {
  test("is described", () => {
    expect([detected("html"), detected("md"), detected("tsx")]).toEqual([
      "HTML document",
      "Markdown document",
      "React component (TSX)",
    ]);
    expect(summaryLine(inspection())).toBe("1 file · 2.0 KB");
    expect(summaryLine(inspection({ source: "folder", fileCount: 3 }))).toBe("Folder · 3 files · 2.0 KB");
    expect(summaryLine(inspection({ source: "zip" }))).toBe("Zip archive · 1 file · 2.0 KB");
    expect([otherFiles(1), otherFiles(2), otherFiles(5)]).toEqual(["", "plus 1 other file", "plus 4 other files"]);
  });

  test("has a tree with each folder once", () => {
    const rows = treeRows(["a.css", "img/a.png", "img/deep/b.png", "img/z.png", "index.html"], "index.html");
    expect(rows.map((row) => `${"  ".repeat(row.depth)}${row.name}${row.folder ? "/" : ""}${row.entry ? " *" : ""}`)).toEqual([
      "a.css",
      "img/",
      "  a.png",
      "  deep/",
      "    b.png",
      "  z.png",
      "index.html *",
    ]);
    expect(new Set(rows.map((row) => row.path)).size).toBe(rows.length);
    // A file of the entry's name further down is not the entry.
    expect(treeRows(["sub/index.html"], "index.html").some((row) => row.entry)).toBe(false);
  });
});

describe("errors of Inspect", () => {
  test("carry the second lines of the spec", () => {
    const cases: [string, string, string][] = [
      ["a.pdf is not supported", "/x/a.pdf", "Upload a .html, .md, .tsx or .jsx file, a folder with an index.html, index.md or index.tsx, or a .zip."],
      ["upload too large (limit 200 MB)", "/x/a.HTML", "Choose a smaller file."],
      ["upload too large (limit 200 MB)", "/x/a.zip", "Choose a smaller zip."],
      ["upload too large (limit 200 MB)", "/x/site", "Choose a smaller folder."],
      ["too many files (limit 2000)", "/x/site", "Split it into smaller uploads."],
      ["a.md is empty", "/x/a.md", "Choose a file with some content."],
      ["a.md could not be read", "/x/a.md", "Try choosing the file again."],
      ["a.zip could not be read as a zip", "/x/a.zip", "The archive looks damaged. Try zipping the folder again."],
      ["This folder is empty", "/x/site", "Nothing to upload."],
      ["This zip is empty", "/x/a.zip", "Nothing to upload."],
      ["The folder could not be read", "/x/site", "Try Choose folder instead."],
      ["Drop one file, one folder or one .zip at a time", "/x/a.md", "Several items were dropped."],
      ["No index.html, index.md, index.tsx or index.jsx found in this folder", "/x/site", ""],
      ["bad path", "/x/a.md", ""],
    ];
    for (const [message, path, secondary] of cases) {
      expect(inspectFailure(message, path)).toEqual({ message, secondary });
    }
  });

  test("show a second line the app wrote", () => {
    const text = "No index.html, index.md, index.tsx or index.jsx found in this folder\nFound dist/index.html. Choose the dist folder instead.";
    expect(inspectFailure(text, "/x/app")).toEqual({
      message: "No index.html, index.md, index.tsx or index.jsx found in this folder",
      secondary: "Found dist/index.html. Choose the dist folder instead.",
    });
    expect(createFailure(text).secondary).toBe("Found dist/index.html. Choose the dist folder instead.");
  });
});

describe("errors of Create", () => {
  test("tell a refusal from a failure to store", () => {
    for (const message of ["upload too large (limit 200 MB)", "too many files (limit 2000)"]) {
      expect(createFailure(message).secondary).toBe("Try a smaller or simpler upload.");
    }
    for (const message of [
      "bad path",
      "title is too long (limit 200 characters)",
      "title must be one line",
      "a.md is empty",
      "a.md could not be read",
      "unsafe path in upload: ../x",
      "duplicate path in upload: A",
    ]) {
      expect(createFailure(message)).toEqual({ message, secondary: "" });
    }
    for (const message of ["import: disk I/O error", "openat index.html: no space left on device"]) {
      expect(createFailure(message).secondary).toBe("The server could not store the upload. See the server log.");
    }
  });
});

describe("import warnings", () => {
  const available = "Available: react, react/jsx-runtime, react-dom, react-dom/client, lucide-react, recharts";
  const source = (path: string, text: string) => ({ path, text });

  test("name what the viewer cannot import", async () => {
    const entry = source(
      "index.tsx",
      [
        'import { useState } from "react";',
        'import _ from "lodash";',
        'import "./styles.css";',
        'import { part } from "./part";',
        'import { gone } from "./gone";',
        'import type { T } from "types-only";',
        "export default function A() { return <b>{_ && part && gone && useState}</b>; }",
      ].join("\n"),
    );
    const part = source("part.ts", 'import x from "lodash"; export const part = x;');
    expect(await importWarnings(inspection({ source: "folder", sources: [entry, part] }))).toEqual([
      `Not in the shared vendor: lodash. ${available}`,
      "CSS imports are not supported: ./styles.css. Use Tailwind classes or inline styles.",
      "Not found in this folder or zip: ./gone",
    ]);
  });

  test("a single file has no neighbours", async () => {
    const entry = source("index.tsx", 'import a from "./a"; import b from "../b"; export default () => a + b;');
    expect(await importWarnings(inspection({ sources: [entry] }))).toEqual([
      "Relative imports need a folder or zip upload: ./a",
      "Relative imports need a folder or zip upload: ../b",
    ]);
  });

  test("are none for a syntax error, other kinds, or without every script", async () => {
    const broken = source("index.tsx", "export default (");
    expect(await importWarnings(inspection({ sources: [broken] }))).toEqual([]);
    const entry = source("index.tsx", 'import "lodash";');
    expect(await importWarnings(inspection({ kind: "html", sources: [entry] }))).toEqual([]);
    // The app sends no script when they are too large together.
    expect(await importWarnings(inspection({ source: "zip", sourcesOmitted: true }))).toEqual([]);
    expect(await importWarnings(inspection({ sources: [entry], sourcesOmitted: true }))).toEqual([]);
  });
});
