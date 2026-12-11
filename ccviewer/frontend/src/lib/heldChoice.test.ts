import { describe, expect, test } from "bun:test";
import { createHeldChoice } from "./heldChoice.ts";

function setup(fail = false) {
  const released: string[][] = [];
  const held = createHeldChoice((paths) => {
    released.push(paths);
    return fail ? Promise.reject(new Error("gone")) : Promise.resolve();
  });
  return { held, released };
}

describe("createHeldChoice", () => {
  test("a first choice releases nothing", () => {
    const { held, released } = setup();
    held.hold(["/up/a/x"]);
    expect(released).toEqual([]);
  });

  test("replacing a choice releases the previous one, and only that", () => {
    const { held, released } = setup();
    held.hold(["/up/a/x"]);
    held.hold(["/up/b/y"]);
    held.hold(["/up/c/z"]);
    expect(released).toEqual([["/up/a/x"], ["/up/b/y"]]);
  });

  test("five replacements leave one choice held, so the cap of four is never reached", () => {
    const { held, released } = setup();
    for (let i = 0; i < 5; i++) held.hold([`/up/${i}/x`]);
    expect(released).toHaveLength(4);
  });

  test("holding the same paths again releases nothing", () => {
    const { held, released } = setup();
    held.hold(["/a/x"]);
    held.hold(["/a/x"]);
    expect(released).toEqual([]);
  });

  test("drop releases the held choice once", () => {
    const { held, released } = setup();
    held.hold(["/up/a/x"]);
    held.drop();
    held.drop();
    expect(released).toEqual([["/up/a/x"]]);
  });

  test("drop with nothing held releases nothing", () => {
    const { held, released } = setup();
    held.drop();
    expect(released).toEqual([]);
  });

  test("a settled choice is not released: the server has done it", () => {
    const { held, released } = setup();
    held.hold(["/up/a/x"]);
    held.settle();
    held.drop();
    held.hold(["/up/b/y"]);
    expect(released).toEqual([]);
  });

  test("a failing release is swallowed", async () => {
    const { held, released } = setup(true);
    held.hold(["/up/a/x"]);
    held.drop();
    await Promise.resolve();
    expect(released).toEqual([["/up/a/x"]]);
  });
});
