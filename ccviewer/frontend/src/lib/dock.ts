// The dock magnification of the section rail (spec 01 line 39).

/** How far from the pointer an icon still grows, in pixels. */
export const DOCK_REACH = 120;
/** The size of the icon under the pointer. */
export const DOCK_MAX = 1.6;

/** The scale of an icon whose center is distance pixels above or below the pointer. */
export function dockScale(distance: number): number {
  return 1 + (DOCK_MAX - 1) * Math.max(0, 1 - Math.abs(distance) / DOCK_REACH);
}
