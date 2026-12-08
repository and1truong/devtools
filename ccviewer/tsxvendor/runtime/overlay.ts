// The full-screen error overlay and the ready signal of the page (spec 10
// section 10, steps 7 and 8). Text goes in as text, never as markup.

import type { OverlayTitle } from "./loader";

export function markReady(): void {
  // "error" stays.
  document.documentElement.dataset.ready ??= "1";
}

/** Shows the first error; what follows from it is left in the console. */
export function showOverlay(title: OverlayTitle, message: string): void {
  console.error(`${title}: ${message}`);
  // An error after the first render leaves "1": the page did start.
  document.documentElement.dataset.ready ??= "error";
  if (document.getElementById("art-err")) return;
  const overlay = document.createElement("div");
  overlay.id = "art-err";
  overlay.setAttribute("role", "alert");
  overlay.style.cssText =
    "position:fixed;inset:0;z-index:2147483647;overflow:auto;box-sizing:border-box;padding:24px;" +
    "background:#111827;color:#f3f4f6;font:13px/1.5 ui-monospace,SFMono-Regular,Menlo,monospace;text-align:left";
  const line = (tag: string, text: string, style: string) => {
    const element = document.createElement(tag);
    element.textContent = text;
    element.style.cssText = style;
    overlay.append(element);
  };
  line("h1", title, "margin:0 0 4px;font:600 18px/1.4 system-ui,sans-serif;color:#fca5a5");
  line("div", location.pathname, "margin:0 0 16px;color:#9ca3af");
  line("pre", message, "margin:0;white-space:pre-wrap;overflow-wrap:anywhere;font:inherit");
  (document.body ?? document.documentElement).append(overlay);
}
