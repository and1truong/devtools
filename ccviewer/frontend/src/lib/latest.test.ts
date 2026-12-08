import { describe, expect, test } from "bun:test";
import { createLatest } from "./latest.ts";

describe("createLatest", () => {
  test("uses answers that arrive in order", () => {
    const latest = createLatest();
    const first = latest.take();
    const second = latest.take();
    expect(first()).toBe(true);
    expect(second()).toBe(true);
  });

  test("drops an answer older than one already used", () => {
    const latest = createLatest();
    const first = latest.take();
    const second = latest.take();
    expect(second()).toBe(true);
    expect(first()).toBe(false);
  });

  test("uses an answer when the later question never gets one", () => {
    const latest = createLatest();
    const first = latest.take();
    latest.take();
    expect(first()).toBe(true);
  });
});
