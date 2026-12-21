// What the shell shares with its screens.

import { createContext, type KeyboardEvent as ReactKeyboardEvent, useContext, useEffect, useLayoutEffect, useRef } from "react";
import { createOverlayStack, trappedIndex } from "../lib/keys.ts";
import type { Router } from "../lib/router.ts";
import type { Source } from "../lib/source.ts";
import type { Info, ListResult } from "../mygo.ts";

export interface App {
  router: Router;
  info: Info;
  /** The source of sessions the list and the screen show. */
  source: Source;
  /** The session list, loaded before the first screen (spec 01 §7.3). */
  sessions: ListResult;
  reloadSessions(): Promise<void>;
}

export const AppContext = createContext<App | null>(null);

export function useApp(): App {
  const app = useContext(AppContext);
  if (!app) throw new Error("no app context");
  return app;
}

// ---- Overlays ----

/** Esc closes the topmost of these first (spec 01 §7.4). */
export const overlays = createOverlayStack();

/** Registers a dialog, popover or menu for as long as it is open. */
export function useOverlay(close: () => void, open = true): void {
  const latest = useRef(close);
  latest.current = close;
  useLayoutEffect(() => (open ? overlays.push(() => latest.current()) : undefined), [open]);
}

/**
 * Keeps Tab among the controls of the overlay whose keydown this is. The overlay
 * itself must be able to take the focus, or a click on its text would let Tab
 * start outside.
 */
export function trapTab(event: ReactKeyboardEvent<HTMLElement>): void {
  if (event.key !== "Tab") return;
  event.preventDefault();
  const controls = [...event.currentTarget.querySelectorAll<HTMLElement>("input, textarea, select, button:not(:disabled), a[href]")];
  const at = controls.indexOf(document.activeElement as HTMLElement);
  controls[trappedIndex(at, controls.length, event.shiftKey)]?.focus();
}

/**
 * Calls dismiss for a click outside host while open. A click inside a frame
 * gives this page no pointer event: that the window lost the focus to a frame
 * tells of it.
 */
export function useDismissOutside(host: { current: HTMLElement | null }, dismiss: () => void, open = true): void {
  const latest = useRef(dismiss);
  latest.current = dismiss;
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (event: PointerEvent) => {
      if (event.target instanceof Node && !host.current?.contains(event.target)) latest.current();
    };
    const onBlur = () => {
      if (document.activeElement instanceof HTMLIFrameElement) latest.current();
    };
    document.addEventListener("pointerdown", onPointerDown);
    window.addEventListener("blur", onBlur);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown);
      window.removeEventListener("blur", onBlur);
    };
  }, [host, open]);
}

// ---- Keys of a screen ----

/** What the keys of spec 01 §7.4 do on the screen shown. */
export interface ScreenKeys {
  /** "/" */
  search?(): void;
  /** 1 to 9 */
  section?(number: number): void;
  /** Esc, with no overlay open */
  closePanel?(): void;
  /** j */
  next?(): void;
  /** k */
  previous?(): void;
}

export const screenKeys = new Set<{ current: ScreenKeys }>();

export function useScreenKeys(keys: ScreenKeys): void {
  const latest = useRef(keys);
  latest.current = keys;
  useLayoutEffect(() => {
    screenKeys.add(latest);
    return () => void screenKeys.delete(latest);
  }, []);
}

/** The text of anything thrown, as the UI shows it verbatim. */
export function errorText(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

/** True for a key press that an input method is still using. */
export function isComposing(event: KeyboardEvent): boolean {
  // WebKit ends the composition before the keydown of the key that ended it,
  // which then only tells by its key code.
  return event.isComposing || event.keyCode === 229;
}
