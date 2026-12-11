// The web `mygo-runtime`: what ccviewer's generated client (src/mygo.ts) and
// DropZone.tsx import from it. The ccweb bundle maps the module name to this
// file (build.ts), so ccviewer's frontend source stays as it is. The types are
// those of mygo-runtime (runtime.test.ts holds them to it).

import type { CallOptions, Cancellable, FileDrop, GoEvent } from "mygo-runtime";
import { createClient, type ClientTable } from "./client.ts";
import { browserEnv, createEvents, STREAM_EVENTS, type Events } from "./events.ts";
import { CallError, rpcCall } from "./rpc.ts";
import { createDrops, sendUpload } from "./upload.ts";

export interface RuntimeDeps {
  /** A call that runs on the server. */
  call(method: string, args: unknown[], options?: CallOptions): Promise<unknown>;
  /** The methods that run in the browser. */
  client: ClientTable;
  events: Events;
  /** Listens for files dropped on the page; each is uploaded first. */
  onFileDrop(listener: (drop: FileDrop) => void): () => void;
}

export interface Runtime {
  bind<A extends unknown[], R>(method: string, args: (...a: A) => unknown[]): Cancellable<A, R>;
  event<T>(name: string): GoEvent<T>;
  onFileDrop(listener: (drop: FileDrop) => void): () => void;
}

export function createRuntime(deps: RuntimeDeps): Runtime {
  const dispatch = (method: string, args: unknown[], options?: CallOptions): Promise<unknown> => {
    // Called at once, with nothing awaited before: a client method may open a tab.
    const local = Object.hasOwn(deps.client, method) ? deps.client[method] : undefined;
    return local ? local(args, options) : deps.call(method, args, options);
  };

  return {
    bind<A extends unknown[], R>(method: string, args: (...a: A) => unknown[]): Cancellable<A, R> {
      const bound = ((...a: A) => dispatch(method, args(...a))) as Cancellable<A, R>;
      bound.with = (options: CallOptions) => (...a: A) => dispatch(method, args(...a), options) as Promise<R>;
      return bound;
    },

    event<T>(name: string): GoEvent<T> {
      // Events that never come in a browser (HistoryStep) get a listener that
      // never fires.
      const streamed = STREAM_EVENTS.includes(name);
      const on = (listener: (payload: T) => void): (() => void) =>
        streamed ? deps.events.subscribe(name, listener as (payload: unknown) => void) : () => {};
      return {
        name,
        on,
        once(listener) {
          const stop = on((payload) => {
            stop();
            listener(payload);
          });
          return stop;
        },
      };
    },

    onFileDrop: (listener) => deps.onFileDrop(listener),
  };
}

/**
 * A file dropped on the page must not replace the app (MyGo's M8 behaviour):
 * every dragover and drop of files is cancelled on the whole document.
 */
export function installDropGuard(target: EventTarget): void {
  const guard = (event: Event) => {
    const types = (event as DragEvent).dataTransfer?.types;
    if (types && Array.from(types).includes("Files")) event.preventDefault();
  };
  target.addEventListener("dragover", guard);
  target.addEventListener("drop", guard);
}

const drops = createDrops({ upload: (prepared) => sendUpload(prepared) });

const real = createRuntime({
  // A call that names a drop whose upload failed fails with the reason.
  call: (method, args, options) => {
    const failed = drops.failure(method, args);
    return failed === null ? rpcCall(method, args, options) : Promise.reject(new CallError(method, failed));
  },
  client: createClient(),
  onFileDrop: drops.subscribe,
  // Looked up at the first listener, not when the module loads.
  events: {
    get bus() {
      return lazyEvents().bus;
    },
    subscribe: (name, listener) => lazyEvents().subscribe(name, listener),
  },
});

let events: Events | undefined;
function lazyEvents(): Events {
  return (events ??= createEvents(browserEnv()));
}

if (typeof document !== "undefined") {
  installDropGuard(document);
  drops.install(document);
}

export function bind<A extends unknown[], R>(method: string, args: (...a: A) => unknown[]): Cancellable<A, R> {
  return real.bind<A, R>(method, args);
}

export function event<T>(name: string): GoEvent<T> {
  return real.event<T>(name);
}

export function onFileDrop(listener: (drop: FileDrop) => void): () => void {
  return real.onFileDrop(listener);
}
