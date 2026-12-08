// Keeps a style element holding the Tailwind CSS of every class name seen: those
// in the sources at once, those that appear in the document later after 50 ms
// (spec 10 section 9.4).

import { showOverlay } from "./overlay";
import { describeError } from "./loader";

const delay = 50;

export async function startTailwind(url: URL, candidates: string[]): Promise<void> {
  const { createTailwind } = (await import(url.href)) as typeof import("../entries/tailwind");
  const compiler = await createTailwind();
  const style = document.createElement("style");
  style.id = "art-tailwind";

  const seen = new Set<string>();
  const pending: string[] = [];
  const note = (name: string) => {
    if (seen.has(name)) return;
    seen.add(name);
    pending.push(name);
  };
  const noteTree = (node: Node) => {
    if (!(node instanceof Element)) return;
    node.classList.forEach(note);
    for (const element of node.querySelectorAll("[class]")) element.classList.forEach(note);
  };
  const build = () => {
    style.textContent = compiler.build(pending.splice(0));
  };

  candidates.forEach(note);
  noteTree(document.documentElement);
  build();
  document.head.append(style);

  let timer: ReturnType<typeof setTimeout> | undefined;
  new MutationObserver((records) => {
    for (const record of records) {
      if (record.type === "attributes") (record.target as Element).classList.forEach(note);
      else record.addedNodes.forEach(noteTree);
    }
    if (pending.length === 0 || timer !== undefined) return;
    timer = setTimeout(() => {
      timer = undefined;
      try {
        build();
      } catch (error) {
        showOverlay("Tailwind failed", describeError(error));
      }
    }, delay);
  }).observe(document.documentElement, { subtree: true, childList: true, attributes: true, attributeFilter: ["class"] });
}
