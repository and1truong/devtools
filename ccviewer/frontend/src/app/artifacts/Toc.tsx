// The table of contents of a Markdown artifact (spec 09 line 93): a panel on the
// left, and on a narrow window a button with a popover. It follows the scroll by
// itself, so that the document is not drawn again.

import { useEffect, useRef, useState } from "react";
import { headingAt } from "../../lib/artifactViewer.ts";
import type { Heading } from "../../lib/markdown/parse.ts";
import { prefs } from "../../lib/storage.ts";
import { trapTab, useDismissOutside, useOverlay } from "../context.ts";

type Root = { current: HTMLElement | null };

// The headings of the document, in the order of the list.
function elementsOf(root: Root, headings: readonly Heading[]): HTMLElement[] {
  const found = new Map<string, HTMLElement>();
  for (const element of root.current?.querySelectorAll<HTMLElement>("h1[id], h2[id], h3[id]") ?? []) {
    found.set(element.id, element);
  }
  return headings.flatMap((heading) => found.get(heading.id) ?? []);
}

// The id of the heading read now, "" with none.
function useCurrentHeading(root: Root, headings: readonly Heading[]): string {
  const [current, setCurrent] = useState("");
  useEffect(() => {
    const elements = elementsOf(root, headings);
    const follow = () => {
      const first = elements[0];
      if (!first) return setCurrent("");
      // Where a heading comes to rest when it is scrolled to, and a little.
      const limit = (parseFloat(getComputedStyle(first).scrollMarginTop) || 0) + 4;
      const page = document.documentElement;
      // At the end of the page the last headings cannot reach the top.
      const atEnd = window.scrollY > 0 && window.scrollY + window.innerHeight >= page.scrollHeight - 2;
      const at = atEnd ? elements.length - 1 : headingAt(elements.length, (i) => elements[i]!.getBoundingClientRect().top, limit);
      setCurrent(elements[at]?.id ?? "");
    };
    follow();
    window.addEventListener("scroll", follow, { passive: true });
    window.addEventListener("resize", follow);
    return () => {
      window.removeEventListener("scroll", follow);
      window.removeEventListener("resize", follow);
    };
  }, [root, headings]);
  return current;
}

// Smoothly, unless the user prefers less motion. The address stays as it is.
function goTo(root: Root, headings: readonly Heading[], id: string): void {
  const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const target = elementsOf(root, headings).find((element) => element.id === id);
  target?.scrollIntoView({ behavior: still ? "auto" : "smooth", block: "start" });
}

function List({ headings, current, onGo }: { headings: readonly Heading[]; current: string; onGo(id: string): void }) {
  if (headings.length === 0) return <p className="toc-none muted">No headings</p>;
  return (
    <ul className="toc-list">
      {headings.map((heading) => (
        <li key={heading.id}>
          <button
            type="button"
            className={`toc-item toc-level-${heading.level}`}
            aria-current={heading.id === current ? "location" : undefined}
            onClick={() => onGo(heading.id)}
          >
            {heading.text}
          </button>
        </li>
      ))}
    </ul>
  );
}

export function Toc({ headings, root }: { headings: readonly Heading[]; root: Root }) {
  const [collapsed, setCollapsed] = useState(() => prefs.artifactTocCollapsed.get());
  const [open, setOpen] = useState(false);
  const host = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const current = useCurrentHeading(root, headings);

  const collapse = (value: boolean) => {
    prefs.artifactTocCollapsed.set(value);
    setCollapsed(value);
  };
  const close = () => {
    button.current?.focus();
    setOpen(false);
  };
  useOverlay(close, open);
  useDismissOutside(host, () => setOpen(false), open);

  const go = (id: string) => goTo(root, headings, id);

  return (
    <>
      <nav className={collapsed ? "toc toc-collapsed" : "toc"} aria-label="On this page">
        <div className="toc-head">
          {!collapsed && <h2>On this page</h2>}
          <button
            type="button"
            className="icon-button"
            aria-expanded={!collapsed}
            aria-label={collapsed ? "Show contents" : "Hide contents"}
            title={collapsed ? "Show contents" : "Hide contents"}
            onClick={() => collapse(!collapsed)}
          >
            {collapsed ? "»" : "«"}
          </button>
        </div>
        {!collapsed && <List headings={headings} current={current} onGo={go} />}
      </nav>
      <div className="toc-narrow" ref={host} onKeyDown={open ? trapTab : undefined}>
        <button
          ref={button}
          type="button"
          className="button toc-button"
          aria-expanded={open}
          onClick={(event) => {
            // WebKit gives a clicked button no focus.
            event.currentTarget.focus();
            setOpen(!open);
          }}
        >
          <strong>On this page</strong>
          <span className="muted">{headings.find((heading) => heading.id === current)?.text}</span>
          <span aria-hidden="true">▾</span>
        </button>
        {open && (
          <div className="toc-popover">
            <List
              headings={headings}
              current={current}
              onGo={(id) => {
                close();
                go(id);
              }}
            />
          </div>
        )}
      </div>
    </>
  );
}
