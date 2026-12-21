// The command palette (spec 01 §7.5): the navigation items, nothing else.

import { useState } from "react";
import { filterByLabel, wrapIndex } from "../lib/keys.ts";
import type { Source } from "../lib/source.ts";
import { isComposing, useOverlay } from "./context.ts";
import { NAV_ITEMS, navPath } from "./NavRail.tsx";

export function CommandPalette({ source, onGo, onClose }: { source: Source; onGo(path: string): void; onClose(): void }) {
  const [text, setText] = useState("");
  const [selected, setSelected] = useState(0);
  const items = filterByLabel(NAV_ITEMS, text);
  useOverlay(onClose);

  const go = (path: string) => {
    onClose();
    onGo(path);
  };

  return (
    <div
      className="backdrop palette-backdrop"
      onMouseDown={(e) => {
        if (e.target === e.currentTarget) onClose();
      }}
    >
      <div className="palette" role="dialog" aria-modal="true" aria-label="Go to">
        <input
          className="palette-input"
          placeholder="Go to…"
          autoFocus
          autoComplete="off"
          spellCheck={false}
          value={text}
          onChange={(e) => {
            setText(e.target.value);
            setSelected(0);
          }}
          onKeyDown={(e) => {
            if (isComposing(e.nativeEvent)) return;
            if (e.key === "ArrowDown" || e.key === "ArrowUp") {
              e.preventDefault();
              setSelected(wrapIndex(selected + (e.key === "ArrowDown" ? 1 : -1), items.length));
            } else if (e.key === "Enter") {
              e.preventDefault();
              const item = items[selected];
              if (item) go(navPath(item.section, source));
            } else if (e.key === "Tab") {
              e.preventDefault(); // the focus stays in the dialog
            }
          }}
        />
        <ul className="palette-list" role="listbox">
          {items.map((item, i) => (
            <li
              key={item.section}
              role="option"
              aria-selected={i === selected}
              className="palette-item"
              onMouseMove={() => setSelected(i)}
              // Keeps the focus in the input.
              onMouseDown={(e) => e.preventDefault()}
              onClick={() => go(navPath(item.section, source))}
            >
              <span aria-hidden="true">{item.icon}</span>
              {item.label}
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
