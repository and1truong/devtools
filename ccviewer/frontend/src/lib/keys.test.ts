import { describe, expect, test } from "bun:test";
import {
  createOverlayStack,
  filterByLabel,
  type KeyInput,
  shortcutFor,
  trappedIndex,
  wrapIndex,
} from "./keys.ts";

const key = (name: string, over: Partial<KeyInput> = {}): KeyInput => ({
  key: name,
  metaKey: false,
  ctrlKey: false,
  altKey: false,
  shiftKey: false,
  ...over,
});

const input = { tagName: "INPUT" };
const textarea = { tagName: "TEXTAREA" };
const select = { tagName: "SELECT" };

describe("shortcutFor", () => {
  test("Cmd+K opens the palette, even while typing, and Ctrl+K does not", () => {
    for (const focus of [null, input, textarea, select]) {
      for (const overlay of [false, true]) {
        expect(shortcutFor(key("k", { metaKey: true }), focus, overlay)).toEqual({ kind: "palette" });
      }
    }
    expect(shortcutFor(key("k", { ctrlKey: true }), null, false)).toBeNull();
    expect(shortcutFor(key("k", { metaKey: true, ctrlKey: true }), null, false)).toBeNull();
    expect(shortcutFor(key("K", { metaKey: true, shiftKey: true }), null, false)).toBeNull();
  });

  test("the other keys are ignored in inputs and textareas, not in a select", () => {
    for (const name of ["/", "1", "9", "j", "k", "Escape"]) {
      expect(shortcutFor(key(name), input, false)).toBeNull();
      expect(shortcutFor(key(name), textarea, false)).toBeNull();
      expect(shortcutFor(key(name), { tagName: "DIV", isContentEditable: true }, false)).toBeNull();
      expect(shortcutFor(key(name), select, false)).not.toBeNull();
    }
  });

  test("names each key", () => {
    expect(shortcutFor(key("/"), null, false)).toEqual({ kind: "search" });
    expect(shortcutFor(key("/", { shiftKey: true }), null, false)).toEqual({ kind: "search" });
    expect(shortcutFor(key("3"), null, false)).toEqual({ kind: "section", number: 3 });
    expect(shortcutFor(key("j"), null, false)).toEqual({ kind: "next" });
    expect(shortcutFor(key("k"), null, false)).toEqual({ kind: "previous" });
    expect(shortcutFor(key("Escape"), null, false)).toEqual({ kind: "closePanel" });
    for (const name of ["0", "J", "x", "Enter", "10"]) expect(shortcutFor(key(name), null, false)).toBeNull();
    for (const modifier of ["metaKey", "ctrlKey", "altKey"] as const) {
      expect(shortcutFor(key("1", { [modifier]: true }), null, false)).toBeNull();
    }
  });

  test("an open overlay takes Esc, even from its input, and blocks the rest", () => {
    expect(shortcutFor(key("Escape"), input, true)).toEqual({ kind: "closeOverlay" });
    expect(shortcutFor(key("Escape"), null, true)).toEqual({ kind: "closeOverlay" });
    for (const name of ["/", "1", "j", "k"]) expect(shortcutFor(key(name), null, true)).toBeNull();
  });

  test("Cmd+[ goes back and Cmd+] forward, not while typing or under an overlay", () => {
    for (const [name, delta] of [["[", -1], ["]", 1]] as const) {
      const press = key(name, { metaKey: true });
      expect(shortcutFor(press, null, false)).toEqual({ kind: "history", delta });
      expect(shortcutFor(press, select, false)).toEqual({ kind: "history", delta });
      expect(shortcutFor(press, input, false)).toBeNull();
      expect(shortcutFor(press, textarea, false)).toBeNull();
      expect(shortcutFor(press, null, true)).toBeNull();
      for (const modifier of ["ctrlKey", "altKey", "shiftKey"] as const) {
        expect(shortcutFor(key(name, { metaKey: true, [modifier]: true }), null, false)).toBeNull();
      }
      expect(shortcutFor(key(name), null, false)).toBeNull();
    }
  });

  test("keys that belong to an input method are left alone", () => {
    expect(shortcutFor(key("Escape", { isComposing: true }), input, true)).toBeNull();
    expect(shortcutFor(key("j", { isComposing: true }), null, false)).toBeNull();
  });
});

test("Esc closes the topmost overlay first", () => {
  const stack = createOverlayStack();
  const closed: string[] = [];
  const removeFirst = stack.push(() => {
    closed.push("first");
    removeFirst();
  });
  const removeSecond = stack.push(() => {
    closed.push("second");
    removeSecond();
  });
  expect(stack.closeTop()).toBe(true);
  expect(closed).toEqual(["second"]);
  expect(stack.isOpen).toBe(true);
  expect(stack.closeTop()).toBe(true);
  expect(closed).toEqual(["second", "first"]);
  expect(stack.isOpen).toBe(false);
  expect(stack.closeTop()).toBe(false);
  removeFirst(); // again: harmless
});

test("an overlay that goes by itself leaves the others", () => {
  const stack = createOverlayStack();
  const closed: string[] = [];
  const remove = stack.push(() => closed.push("a"));
  stack.push(() => closed.push("b"));
  remove();
  stack.closeTop();
  expect(closed).toEqual(["b"]);
});

test("Tab stays inside a dialog", () => {
  expect(trappedIndex(0, 3, false)).toBe(1);
  expect(trappedIndex(2, 3, false)).toBe(0);
  expect(trappedIndex(0, 3, true)).toBe(2);
  expect(trappedIndex(-1, 3, false)).toBe(0);
  expect(trappedIndex(-1, 3, true)).toBe(2);
  expect(trappedIndex(0, 1, false)).toBe(0);
  expect(trappedIndex(0, 0, false)).toBe(-1);
});

test("palette selection wraps around", () => {
  expect(wrapIndex(-1, 2)).toBe(1);
  expect(wrapIndex(2, 2)).toBe(0);
  expect(wrapIndex(5, 0)).toBe(0);
});

test("palette filter is a case-insensitive substring of the label", () => {
  const items = [{ label: "Sessions" }, { label: "Artifacts" }];
  expect(filterByLabel(items, "")).toEqual(items);
  expect(filterByLabel(items, "SESS")).toEqual([items[0]!]);
  expect(filterByLabel(items, "act")).toEqual([items[1]!]);
  expect(filterByLabel(items, "s")).toEqual(items);
  expect(filterByLabel(items, "library")).toEqual([]);
});
