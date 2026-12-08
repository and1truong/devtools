import { describe, expect, test } from "bun:test";
import { createPanel, markedSection, type PanelAction, type PanelState, reducePanel } from "./panel.ts";

const run = (state: PanelState, ...actions: PanelAction[]) => actions.reduce(reducePanel, state);
const start = (open = true) => run(createPanel(open), { type: "default", ids: ["overview"] });

describe("the panel", () => {
  test("starts with its default, built and marked", () => {
    const state = start();
    expect(state).toMatchObject({ open: true, expanded: ["overview"], built: ["overview"] });
    expect(markedSection(state)).toBe("overview");
  });

  test("an icon opens its section, collapses the others and asks to scroll", () => {
    const state = run(start(), { type: "icon", id: "tools" });
    expect(state.expanded).toEqual(["tools"]);
    expect(state.scroll).toEqual({ id: "tools", n: 1 });
    expect(state.built).toEqual(["overview", "tools"]);
    expect(markedSection(state)).toBe("tools");
  });

  test("the icon of the only open section closes the panel, and opens it again", () => {
    const closed = run(start(), { type: "icon", id: "overview" });
    expect(closed.open).toBe(false);
    expect(markedSection(closed)).toBeNull();
    expect(run(closed, { type: "icon", id: "overview" }).open).toBe(true);
  });

  test("with a second section open the icon keeps the panel and leaves that one alone", () => {
    const state = run(start(), { type: "title", id: "tools" }, { type: "icon", id: "overview" });
    expect(state).toMatchObject({ open: true, expanded: ["overview"] });
  });

  test("a number key never closes", () => {
    expect(run(start(), { type: "show", id: "overview" }).open).toBe(true);
  });

  test("a title toggles its own section only", () => {
    const both = run(start(), { type: "title", id: "tools" });
    expect(both.expanded).toEqual(["overview", "tools"]);
    const one = run(both, { type: "title", id: "overview" });
    expect(one.expanded).toEqual(["tools"]);
    expect(markedSection(one)).toBe("tools");
  });

  test("expand all and collapse all", () => {
    const all = run(start(), { type: "expandAll", ids: ["a", "b"] });
    expect(all.expanded).toEqual(["a", "b"]);
    const none = run(all, { type: "collapseAll" });
    expect(none.expanded).toEqual([]);
    expect(none.built).toEqual(["overview", "a", "b"]);
    expect(markedSection(none)).toBeNull();
  });

  test("nothing is built while the panel is closed", () => {
    const closed = start(false);
    expect(closed).toMatchObject({ open: false, expanded: ["overview"], built: [] });
    expect(run(closed, { type: "reopen" }).built).toEqual(["overview"]);
  });

  test("the default applies once, and not over a choice", () => {
    expect(run(start(), { type: "default", ids: ["insights"] }).expanded).toEqual(["overview"]);
    const chosen = run(createPanel(true), { type: "show", id: "tools" }, { type: "default", ids: ["insights"] });
    expect(chosen.expanded).toEqual(["tools"]);
  });

  test("closing a closed panel changes nothing", () => {
    const closed = start(false);
    expect(reducePanel(closed, { type: "close" })).toBe(closed);
  });
});
