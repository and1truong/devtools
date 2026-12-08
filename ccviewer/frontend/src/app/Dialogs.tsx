// In-app confirm and prompt, in place of the browser's, which a WKWebView does
// not promise to show (decision B). Await the answer, then act on it.

import { type KeyboardEvent, useEffect, useRef, useState, useSyncExternalStore } from "react";
import { trappedIndex } from "../lib/keys.ts";
import { isComposing, useOverlay } from "./context.ts";

export interface ConfirmOptions {
  message: string;
  detail?: string;
  /** Lines naming what is asked about, such as a title and a path. */
  facts?: string[];
  confirmLabel?: string;
  cancelLabel?: string;
  /** Cancel has the focus, so Enter does not go through with it. */
  cancelIsDefault?: boolean;
}

export interface PromptOptions {
  message: string;
  defaultValue?: string;
  placeholder?: string;
  maxLength?: number;
}

type Request = { id: number } & (
  | { kind: "confirm"; options: ConfirmOptions; answer(ok: boolean): void }
  | { kind: "prompt"; options: PromptOptions; answer(text: string | null): void }
);

let current: Request | null = null;
let nextId = 0;
const listeners = new Set<() => void>();

function show(request: Request | null): void {
  current = request;
  for (const listener of listeners) listener();
}

/** Answers the open dialog as Cancel would, as when the screen changes. */
export function cancelDialogs(): void {
  const request = current;
  if (!request) return;
  show(null);
  if (request.kind === "confirm") request.answer(false);
  else request.answer(null);
}

export function confirmDialog(options: ConfirmOptions): Promise<boolean> {
  cancelDialogs();
  return new Promise((answer) => show({ id: ++nextId, kind: "confirm", options, answer }));
}

/** Resolves with the text, or null for Cancel. */
export function promptDialog(options: PromptOptions): Promise<string | null> {
  cancelDialogs();
  return new Promise((answer) => show({ id: ++nextId, kind: "prompt", options, answer }));
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function DialogHost() {
  const request = useSyncExternalStore(subscribe, () => current);
  return request && <Dialog key={request.id} request={request} />;
}

function Dialog({ request }: { request: Request }) {
  const form = useRef<HTMLFormElement>(null);
  const first = useRef<HTMLElement | null>(null);
  const [text, setText] = useState(request.kind === "prompt" ? (request.options.defaultValue ?? "") : "");
  useOverlay(cancelDialogs);

  useEffect(() => {
    const before = document.activeElement;
    first.current?.focus();
    if (first.current instanceof HTMLInputElement) first.current.select();
    return () => {
      if (before instanceof HTMLElement && before.isConnected) before.focus();
    };
  }, []);

  const accept = () => {
    show(null);
    if (request.kind === "confirm") request.answer(true);
    else request.answer(text);
  };

  const trapTab = (e: KeyboardEvent) => {
    if (e.key === "Enter" && isComposing(e.nativeEvent)) e.preventDefault();
    if (e.key !== "Tab") return;
    e.preventDefault();
    const focusable = [...(form.current?.querySelectorAll<HTMLElement>("input, button") ?? [])];
    const at = focusable.indexOf(document.activeElement as HTMLElement);
    focusable[trappedIndex(at, focusable.length, e.shiftKey)]?.focus();
  };

  const confirm = request.kind === "confirm" ? request.options : null;
  const setFirst = (element: HTMLElement | null) => {
    first.current = element;
  };

  return (
    <div className="backdrop">
      <form
        ref={form}
        className="dialog"
        role="dialog"
        aria-modal="true"
        aria-label={request.options.message}
        onKeyDown={trapTab}
        onSubmit={(e) => {
          e.preventDefault();
          accept();
        }}
      >
        <p className="dialog-message">{request.options.message}</p>
        {confirm?.detail && <p className="dialog-detail">{confirm.detail}</p>}
        {confirm?.facts?.map((fact, i) => (
          <p key={i} className="dialog-fact">
            {fact}
          </p>
        ))}
        {request.kind === "prompt" && (
          <input
            ref={setFirst}
            className="text-input"
            aria-label={request.options.message}
            placeholder={request.options.placeholder}
            maxLength={request.options.maxLength}
            autoComplete="off"
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
        )}
        <div className="dialog-buttons">
          <button type="button" className="button" ref={confirm?.cancelIsDefault ? setFirst : undefined} onClick={cancelDialogs}>
            {confirm?.cancelLabel ?? "Cancel"}
          </button>
          <button type="submit" className="button button-primary" ref={confirm && !confirm.cancelIsDefault ? setFirst : undefined}>
            {confirm?.confirmLabel ?? "OK"}
          </button>
        </div>
      </form>
    </div>
  );
}
