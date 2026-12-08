// Global keyboard shortcuts (spec 01 §7.4) and the list logic of the command
// palette (§7.5).

export interface KeyInput {
  key: string;
  metaKey: boolean;
  ctrlKey: boolean;
  altKey: boolean;
  shiftKey: boolean;
  /** Set while an input method composes text, as when typing Vietnamese. */
  isComposing?: boolean;
}

/** The element that has the focus, as far as shortcuts care. */
export interface FocusTarget {
  tagName?: string;
  isContentEditable?: boolean;
}

export type Shortcut =
  | { kind: "palette" }
  | { kind: "closeOverlay" }
  | { kind: "history"; delta: -1 | 1 }
  | { kind: "search" }
  | { kind: "section"; number: number }
  | { kind: "closePanel" }
  | { kind: "next" }
  | { kind: "previous" };

// A select does not count: shortcuts work while one is focused.
export function isTyping(focus: FocusTarget | null): boolean {
  if (!focus) return false;
  const tag = focus.tagName?.toUpperCase();
  return tag === "INPUT" || tag === "TEXTAREA" || focus.isContentEditable === true;
}

/**
 * The shortcut a key press stands for, or null. While an overlay is open, only
 * the palette key and Esc act.
 */
export function shortcutFor(key: KeyInput, focus: FocusTarget | null, overlayOpen: boolean): Shortcut | null {
  if (key.isComposing) return null;
  // Cmd only, not Ctrl; it works while typing too.
  if (key.metaKey && !key.ctrlKey && !key.altKey && !key.shiftKey && key.key.toLowerCase() === "k") {
    return { kind: "palette" };
  }
  // Back and Forward. Not while typing or under an overlay: leaving a screen
  // discards an unsaved form.
  if (key.metaKey && !key.ctrlKey && !key.altKey && !key.shiftKey && (key.key === "[" || key.key === "]")) {
    return overlayOpen || isTyping(focus) ? null : { kind: "history", delta: key.key === "[" ? -1 : 1 };
  }
  if (key.metaKey || key.ctrlKey || key.altKey) return null;
  if (key.key === "Escape") {
    if (overlayOpen) return { kind: "closeOverlay" };
    return isTyping(focus) ? null : { kind: "closePanel" };
  }
  if (overlayOpen || isTyping(focus)) return null;
  if (key.key === "/") return { kind: "search" };
  if (/^[1-9]$/.test(key.key)) return { kind: "section", number: Number(key.key) };
  if (key.key === "j") return { kind: "next" };
  if (key.key === "k") return { kind: "previous" };
  return null;
}

/** The open overlays (dialogs, popovers, menus, the palette), newest last. */
export function createOverlayStack() {
  const open: { close: () => void }[] = [];
  return {
    /** Returns the function that takes this overlay out again. */
    push(close: () => void): () => void {
      const entry = { close };
      open.push(entry);
      return () => {
        const at = open.indexOf(entry);
        if (at >= 0) open.splice(at, 1);
      };
    },
    /** Closes the topmost overlay, which removes itself as it goes. */
    closeTop(): boolean {
      const top = open.at(-1);
      top?.close();
      return top !== undefined;
    },
    get isOpen(): boolean {
      return open.length > 0;
    },
  };
}

/**
 * The index Tab or Shift+Tab moves to among the count focusable elements of a
 * dialog, which keeps the focus inside. -1 for current means none of them.
 */
export function trappedIndex(current: number, count: number, backwards: boolean): number {
  if (count <= 0) return -1;
  if (current < 0) return backwards ? count - 1 : 0;
  return wrapIndex(current + (backwards ? -1 : 1), count);
}

/** The index inside a list of count items, wrapping around at both ends. */
export function wrapIndex(index: number, count: number): number {
  return count <= 0 ? 0 : ((index % count) + count) % count;
}

/** The items whose label contains the text, ignoring case. */
export function filterByLabel<T extends { label: string }>(items: readonly T[], text: string): T[] {
  const wanted = text.toLowerCase();
  return items.filter((item) => item.label.toLowerCase().includes(wanted));
}
