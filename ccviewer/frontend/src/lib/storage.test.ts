import { expect, test } from "bun:test";
import { type KeyValue, type Pref, prefs } from "./storage.ts";

function memory(values: Record<string, string> = {}): KeyValue & { values: Record<string, string> } {
  return {
    values,
    getItem: (key) => values[key] ?? null,
    setItem: (key, value) => {
      values[key] = value;
    },
  };
}

const cases: [keyof typeof prefs, string, unknown, [string, unknown][]][] = [
  ["summaryCollapsed", "cc.summary.collapsed", false, [["1", true], ["0", false]]],
  ["railOpen", "cc.rail.open", true, [["0", false], ["1", true]]],
  ["artifactSort", "cc.art.sort", "newest", [["newest", "newest"], ["oldest", "oldest"], ["title", "title"]]],
  ["artifactLayout", "cc.art.layout", "grid", [["grid", "grid"], ["list", "list"]]],
  ["artifactTocCollapsed", "cc.art.toc", false, [["1", true], ["0", false]]],
];

test.each(cases)("%s", (name, key, fallback, stored) => {
  const p = prefs[name] as Pref<unknown>;
  expect(p.key).toBe(key);
  expect(p.get(memory())).toBe(fallback);
  for (const invalid of ["", "true", "yes", "2", "Grid", " 1", "null", "__proto__"]) {
    expect(p.get(memory({ [key]: invalid }))).toBe(fallback);
  }
  for (const [text, value] of stored) {
    expect(p.get(memory({ [key]: text }))).toBe(value);
    const storage = memory();
    p.set(value, storage);
    expect(storage.values).toEqual({ [key]: text });
  }
});

test("a storage that throws gives the default and keeps quiet", () => {
  const broken: KeyValue = {
    getItem: () => {
      throw new Error("denied");
    },
    setItem: () => {
      throw new Error("full");
    },
  };
  expect(prefs.railOpen.get(broken)).toBe(true);
  expect(() => prefs.railOpen.set(false, broken)).not.toThrow();
  expect(prefs.artifactSort.get(null)).toBe("newest");
});

test("a value outside the choices is not written", () => {
  const storage = memory();
  (prefs.artifactSort as Pref<string>).set("size", storage);
  expect(storage.values).toEqual({});
});
