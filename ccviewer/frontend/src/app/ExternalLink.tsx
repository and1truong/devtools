// A web or mail link of the app's own page (docs/plan/04-security.md R14). Its
// destination is always to be seen: in its tooltip, and at the bottom left of
// the window while it is hovered or focused. A click hands it to the system,
// after a question when its text names another host.

import { type MouseEvent, type ReactNode, useEffect, useState, useSyncExternalStore } from "react";
import { linkMismatch, shownAddress } from "../lib/links.ts";
import { AppInfo } from "../mygo.ts";
import { errorText } from "./context.ts";
import { confirmDialog } from "./Dialogs.tsx";
import { showToast } from "./Toasts.tsx";

// ---- The status line ----

// What is hovered or focused now, the latest last.
let pointed: { url: string }[] = [];
const listeners = new Set<() => void>();

function change(next: { url: string }[]): void {
  pointed = next;
  for (const listener of listeners) listener();
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

// One reason to show the destination of a link, hover or focus.
function createPointer() {
  let entry: { url: string } | null = null;
  const off = () => {
    const was = entry;
    entry = null;
    if (was) change(pointed.filter((other) => other !== was));
  };
  return {
    on(url: string): void {
      off();
      entry = { url };
      change([...pointed, entry]);
    },
    off,
  };
}

export function LinkStatus() {
  const url = useSyncExternalStore(subscribe, () => pointed.at(-1)?.url ?? null);
  return url === null ? null : <div className="link-status">{shownAddress(url)}</div>;
}

// ---- The link ----

export async function openLink(href: string, text: string): Promise<void> {
  const mismatch = linkMismatch(text, href);
  if (mismatch) {
    const open = await confirmDialog({
      message: `The link text says ${mismatch.says} but it opens ${mismatch.opens}. Open ${mismatch.opens}?`,
      detail: href,
      confirmLabel: "Open",
      cancelIsDefault: true,
    });
    if (!open) return;
  }
  await AppInfo.openExternal(href).catch((error) => showToast(errorText(error)));
}

export function ExternalLink({
  href,
  text,
  title,
  children,
}: {
  href: string;
  /** The text of the link as it reads, compared with where it goes. */
  text: string;
  title?: string;
  children: ReactNode;
}) {
  const [hover] = useState(createPointer);
  const [focus] = useState(createPointer);
  // A link can go away while it is pointed at, with no event to say so.
  useEffect(
    () => () => {
      hover.off();
      focus.off();
    },
    [hover, focus, href],
  );
  return (
    <a
      href={href}
      data-link="web"
      title={title ? `${title} — ${href}` : href}
      rel="noopener noreferrer"
      onClick={(event: MouseEvent) => {
        // Before the shell's listener, which then leaves the click alone.
        event.preventDefault();
        void openLink(href, text);
      }}
      onMouseEnter={() => hover.on(href)}
      onMouseLeave={hover.off}
      onFocus={() => focus.on(href)}
      onBlur={focus.off}
    >
      {children}
    </a>
  );
}
