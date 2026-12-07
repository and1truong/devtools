// Notifications (spec 01 §7.6): a dark pill at the bottom, one at a time, for
// 2.2 s, or 6 s with an action such as Undo. The shell clears it when the
// screen changes, so show it after navigating, not before.

import { useSyncExternalStore } from "react";

export interface ToastAction {
  label: string;
  run(): void;
}

interface Toast {
  id: number;
  message: string;
  action?: ToastAction;
}

const PLAIN_MS = 2200;
const ACTION_MS = 6000;

let current: Toast | null = null;
let nextId = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
const listeners = new Set<() => void>();

function set(toast: Toast | null): void {
  clearTimeout(timer);
  current = toast;
  if (toast) timer = setTimeout(() => set(null), toast.action ? ACTION_MS : PLAIN_MS);
  for (const listener of listeners) listener();
}

export function showToast(message: string, action?: ToastAction): void {
  set({ id: ++nextId, message, ...(action && { action }) });
}

export function clearToast(): void {
  if (current) set(null);
}

function subscribe(listener: () => void): () => void {
  listeners.add(listener);
  return () => void listeners.delete(listener);
}

export function Toasts() {
  const toast = useSyncExternalStore(subscribe, () => current);
  return (
    <div className="toasts" role="status">
      {toast && (
        <div className="toast" key={toast.id}>
          <span>{toast.message}</span>
          {toast.action && (
            <button
              type="button"
              className="toast-action"
              onClick={() => {
                const { action } = toast;
                clearToast();
                action?.run();
              }}
            >
              {toast.action.label}
            </button>
          )}
        </div>
      )}
    </div>
  );
}
