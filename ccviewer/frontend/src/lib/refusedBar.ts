// When "Open site in browser" of the viewer's "tried to open" bar may act
// (docs/plan/04-security.md R13). The artifact decides when the bar shows and
// what it says, so it could change it just as the user goes to click: the button
// acts only on an address that has been on the screen for a second.

import type { RefusedLink } from "./frames.ts";

export const OPEN_DELAY_MS = 1000;

/** One content of the bar. A change is a new object. */
export interface RefusedBar {
  readonly link: RefusedLink;
  /** When it came on the screen; null until it has. */
  readonly shownAt: number | null;
  /** The delay is over: the button is enabled. */
  readonly ready: boolean;
}

/** The bar after a refusal. The same address again changes nothing: its time runs on. */
export function barFor(before: RefusedBar | null, link: RefusedLink): RefusedBar {
  return before?.link.url === link.url ? before : { link, shownAt: null, ready: false };
}

/** The bar now, once what bar says has been drawn: unchanged if it says something else by now. */
export function onScreen(now: RefusedBar | null, bar: RefusedBar, time: number): RefusedBar | null {
  return now === bar && bar.shownAt === null ? { ...bar, shownAt: time } : now;
}

/** The bar now, once the delay of bar is over: unchanged if it says something else by now. */
export function enabled(now: RefusedBar | null, bar: RefusedBar): RefusedBar | null {
  return now === bar && bar.shownAt !== null ? { ...bar, ready: true } : now;
}

/**
 * The address a click may open, or null. drawn is the bar the clicked button was
 * drawn with, so what opens is what it showed. A click counts from when it was
 * made (clicked, the event's time stamp), also if the page, kept busy, hears of
 * it later; never from after now.
 */
export function addressToOpen(drawn: RefusedBar, clicked: number, now: number): string | null {
  if (drawn.shownAt === null) return null;
  return Math.min(clicked, now) - drawn.shownAt >= OPEN_DELAY_MS ? drawn.link.url : null;
}
