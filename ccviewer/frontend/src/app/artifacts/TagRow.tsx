// The tag filter above the artifacts (spec 09 line 59): the chips most wanted,
// and every tag behind "All tags".

import { useEffect, useRef, useState } from "react";
import { findChoices, rowChoices, type TagChoice } from "../../lib/artifactFilters.ts";
import { trapTab, useOverlay } from "../context.ts";

export function TagRow({
  choices,
  total,
  onToggle,
  onClear,
}: {
  choices: readonly TagChoice[];
  /** How many tags there are. */
  total: number;
  onToggle(tag: string): void;
  /** Absent when nothing filters. */
  onClear: (() => void) | undefined;
}) {
  const [open, setOpen] = useState(false);
  const host = useRef<HTMLSpanElement>(null);
  const all = useRef<HTMLButtonElement>(null);
  return (
    <div className="art-tags">
      <span className="muted">Tags</span>
      {rowChoices(choices).map(({ name, count, selected }) => (
        <button key={name} type="button" className="chip chip-button art-chip" aria-pressed={selected} onClick={() => onToggle(name)}>
          {name} <span className="art-chip-count">{count}</span>
        </button>
      ))}
      <span className="menu-host" ref={host}>
        <button
          ref={all}
          type="button"
          className="chip chip-button art-chip"
          aria-haspopup="true"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          All tags · {total} ▾
        </button>
        {open && (
          <AllTags
            choices={choices}
            host={host}
            onToggle={onToggle}
            onClose={() => {
              setOpen(false);
              all.current?.focus();
            }}
            onDismiss={() => setOpen(false)}
          />
        )}
      </span>
      {onClear && (
        <button type="button" className="link-button" onClick={onClear}>
          Clear filters
        </button>
      )}
    </div>
  );
}

function AllTags({
  choices,
  host,
  onToggle,
  onClose,
  onDismiss,
}: {
  choices: readonly TagChoice[];
  host: { current: HTMLElement | null };
  onToggle(tag: string): void;
  onClose(): void;
  /** Closes for a click elsewhere, which keeps the focus. */
  onDismiss(): void;
}) {
  const [text, setText] = useState("");
  const dismiss = useRef(onDismiss);
  dismiss.current = onDismiss;
  useOverlay(onClose);

  useEffect(() => {
    const onPointerDown = (event: PointerEvent) => {
      if (event.target instanceof Node && !host.current?.contains(event.target)) dismiss.current();
    };
    document.addEventListener("pointerdown", onPointerDown);
    return () => document.removeEventListener("pointerdown", onPointerDown);
  }, [host]);

  return (
    <div className="menu" role="dialog" aria-label="All tags" tabIndex={-1} onKeyDown={trapTab}>
      <input
        className="text-input"
        aria-label="Filter tags"
        placeholder="Filter tags"
        autoComplete="off"
        spellCheck={false}
        autoFocus
        value={text}
        onChange={(event) => setText(event.target.value)}
      />
      <div className="menu-items">
        {choices.length === 0 && <p className="muted">No tags</p>}
        {findChoices(choices, text).map(({ name, count, selected }) => (
          <label key={name} className="menu-item art-check">
            <input type="checkbox" checked={selected} onChange={() => onToggle(name)} />
            <span>{name}</span>
            <span className="art-chip-count">{count}</span>
          </label>
        ))}
      </div>
    </div>
  );
}
