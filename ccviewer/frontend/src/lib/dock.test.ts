import { expect, test } from "bun:test";
import { DOCK_MAX, DOCK_REACH, dockScale } from "./dock.ts";

test("the icon under the pointer is the largest", () => {
  expect(dockScale(0)).toBeCloseTo(DOCK_MAX);
});

test("the scale falls linearly with the distance, on both sides", () => {
  expect(dockScale(DOCK_REACH / 2)).toBeCloseTo(1.3);
  expect(dockScale(-DOCK_REACH / 2)).toBeCloseTo(1.3);
  expect(dockScale(30)).toBeCloseTo(1.45);
});

test("from the reach on an icon keeps its size", () => {
  expect(dockScale(DOCK_REACH)).toBe(1);
  expect(dockScale(500)).toBe(1);
});
