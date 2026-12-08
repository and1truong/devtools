import { describe, expect, test } from "bun:test";
import { addressToOpen, barFor, enabled, OPEN_DELAY_MS, onScreen, type RefusedBar } from "./refusedBar.ts";

const harmless = { url: "https://harmless.invalid/", host: "harmless.invalid" };
const other = { url: "https://other.invalid/", host: "other.invalid" };

// A bar that came on the screen at a time.
const drawnAt = (link: typeof harmless, time: number): RefusedBar => {
  const bar = barFor(null, link);
  return onScreen(bar, bar, time)!;
};

describe("the delay of Open site in browser", () => {
  test("is one second", () => {
    expect(OPEN_DELAY_MS).toBe(1000);
  });

  test("a new bar opens nothing: not before it is drawn, nor for a second after", () => {
    const bar = barFor(null, harmless);
    expect(bar).toEqual({ link: harmless, shownAt: null, ready: false });
    // However long the page took to draw it.
    expect(addressToOpen(bar, 1e9, 1e9)).toBeNull();

    const drawn = drawnAt(harmless, 5000);
    expect(drawn.ready).toBe(false);
    for (const time of [0, 4999, 5000, 5001, 5999]) {
      expect([time, addressToOpen(drawn, time, time)]).toEqual([time, null]);
    }
    for (const time of [6000, 6001, 60_000]) {
      expect([time, addressToOpen(drawn, time, time)]).toEqual([time, harmless.url]);
    }
  });

  test("a click made during the delay stays refused when it is heard of after it", () => {
    const drawn = drawnAt(harmless, 5000);
    expect(addressToOpen(drawn, 5500, 9000)).toBeNull();
    // A time stamp of another clock, ahead of now: now counts.
    expect(addressToOpen(drawn, 1.7e12, 5500)).toBeNull();
    expect(addressToOpen(drawn, 1.7e12, 6000)).toBe(harmless.url);
    expect(addressToOpen(drawn, Number.NaN, 9000)).toBeNull();
  });

  test("another address starts the delay again, and opens only itself", () => {
    const first = drawnAt(harmless, 0);
    const second = barFor(enabled(first, first), other);
    expect(second).toEqual({ link: other, shownAt: null, ready: false });
    expect(addressToOpen(second, 5000, 5000)).toBeNull();
    const drawn = onScreen(second, second, 5000)!;
    expect(addressToOpen(drawn, 5999, 5999)).toBeNull();
    expect(addressToOpen(drawn, 6000, 6000)).toBe(other.url);
    // A click on the button as it was drawn before opens what that one showed.
    expect(addressToOpen(first, 6000, 6000)).toBe(harmless.url);
    // Back to the first address: a change like any other.
    expect(barFor(drawn, harmless)).toEqual({ link: harmless, shownAt: null, ready: false });
  });

  test("the same address again keeps the bar and its time", () => {
    const drawn = drawnAt(harmless, 0);
    expect(barFor(drawn, { ...harmless })).toBe(drawn);
    const ready = enabled(drawn, drawn)!;
    expect(barFor(ready, harmless)).toBe(ready);
    // Two addresses of one host are two addresses.
    expect(barFor(ready, { url: `${harmless.url}x`, host: harmless.host }).ready).toBe(false);
  });

  test("a bar that is gone or has changed gets no time and no button", () => {
    const bar = barFor(null, harmless);
    const next = barFor(bar, other);
    expect(onScreen(next, bar, 1)).toBe(next);
    expect(onScreen(null, bar, 1)).toBeNull();
    const drawn = onScreen(bar, bar, 1)!;
    expect(enabled(next, drawn)).toBe(next);
    expect(enabled(null, drawn)).toBeNull();
    // Dismissed or reloaded, then raised again: a new bar, a new delay.
    expect(barFor(null, harmless)).toEqual({ link: harmless, shownAt: null, ready: false });
  });

  test("the button is enabled only for a bar that was drawn, and its time is set once", () => {
    const bar = barFor(null, harmless);
    expect(enabled(bar, bar)).toBe(bar);
    const drawn = onScreen(bar, bar, 7)!;
    expect(onScreen(drawn, drawn, 8)).toBe(drawn);
    expect(enabled(drawn, drawn)).toEqual({ link: harmless, shownAt: 7, ready: true });
  });
});
