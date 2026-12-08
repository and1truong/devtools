import { describe, expect, test } from "bun:test";
import { formSlug, storedPath } from "./slugForm.ts";

// The pattern of an id (spec 09 line 13): the app takes a slug of this form as
// it is.
const ID = /^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$/;

describe("formSlug", () => {
  test("drops diacritics and writes đ as d, composed or decomposed", () => {
    for (const title of ["Báo cáo tài chính", "Báo cáo tài chính".normalize("NFD")]) {
      expect(formSlug(title)).toBe("bao-cao-tai-chinh");
    }
    expect(formSlug("Đổi tên đường")).toBe("doi-ten-duong");
    expect(formSlug("İstanbul Ångström")).toBe("istanbul-angstrom");
  });

  test("lowercases, and makes one hyphen of every run of other characters", () => {
    expect(formSlug("  Q3 -- Report (v2.1)!  ")).toBe("q3-report-v2-1");
    expect(formSlug("a_b/c\\d")).toBe("a-b-c-d");
  });

  test("is empty without a letter or digit it can keep", () => {
    for (const title of ["", "   ", "---", "日本語", "🎉"]) expect(formSlug(title)).toBe("");
  });

  test("is 60 characters at most and an id", () => {
    expect(formSlug("a".repeat(80))).toBe("a".repeat(60));
    // The cut falls after a hyphen.
    expect(formSlug(`${"a".repeat(59)} bcd`)).toBe("a".repeat(59));
    for (const title of ["a".repeat(80), `-${"ab ".repeat(40)}`, "x", "Đ"]) expect(formSlug(title)).toMatch(ID);
  });
});

describe("storedPath", () => {
  test("is the entry in the folder of the slug", () => {
    expect(storedPath("Ramp up", "dash.zip", "index.tsx")).toBe("items/ramp-up/index.tsx");
  });

  test("falls back as the app does", () => {
    expect(storedPath("", "Sales Q3.HTML", "index.html")).toBe("items/sales-q3/index.html");
    expect(storedPath("日本", "v1.2", "index.html")).toBe("items/v1-2/index.html");
    expect(storedPath("", "日本.md", "index.md")).toBe("items/artifact/index.md");
  });

  test("numbers the names of pages", () => {
    expect(storedPath("New", "a.md", "index.md")).toBe("items/new-2/index.md");
    expect(storedPath("Trash", "a.md", "index.md")).toBe("items/trash-2/index.md");
  });
});
