// What the shell shares with its screens.

import { createContext, useContext, useLayoutEffect, useRef } from "react";
import { createOverlayStack } from "../lib/keys.ts";
import type { Router } from "../lib/router.ts";
import type { Info, ListResult } from "../mygo.ts";

export interface App {
  router: Router;
  info: Info;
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
