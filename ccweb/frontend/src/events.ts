// Events from the server (docs/ccweb/01-architecture.md section 7). A browser
// allows six connections per host, so one stream serves the whole profile: the
// tab that holds the Web Lock "ccweb-events" opens the EventSource and relays
// every event over a BroadcastChannel; every tab, the holder too, delivers what
// it hears to its listeners. Event ids make a hand-over lose nothing: a new
// holder asks for what came after the last id it heard.
//
// The pure parts (messages, id bookkeeping, delivery) and the controller run
// against small interfaces, so the tests need no browser.

/** The events the server sends on the stream (rpc-split.json: "sse"). */
export const STREAM_EVENTS: readonly string[] = ["InsightProgress"];

export const LOCK_NAME = "ccweb-events";
export const CHANNEL_NAME = "ccweb-events";

/** What goes over the channel, and the only shapes a tab accepts from it. */
export type EventMessage = { kind: "event"; id: number; name: string; data: unknown } | { kind: "reset" };

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isId(value: unknown): value is number {
  return typeof value === "number" && Number.isSafeInteger(value) && value > 0;
}

/** The message a value is, or null: any other shape is ignored. */
export function parseMessage(value: unknown): EventMessage | null {
  if (!isRecord(value)) return null;
  const keys = Object.keys(value).sort().join(",");
  if (value.kind === "reset" && keys === "kind") return { kind: "reset" };
  if (
    value.kind === "event" &&
    keys === "data,id,kind,name" &&
    isId(value.id) &&
    typeof value.name === "string" &&
    STREAM_EVENTS.includes(value.name)
  ) {
    return { kind: "event", id: value.id, name: value.name, data: value.data };
  }
  return null;
}

/**
 * An event of the stream as a message; null if its id or its JSON is bad. Ids
 * are unique across server runs (the hub starts them at the time of the start,
 * about 1.8e15, which Number holds exactly), so a stale id never hides the
 * events of a restarted server: the server answers it with a reset.
 */
export function parseStreamEvent(name: string, lastEventId: string | undefined, data: string | undefined): EventMessage | null {
  if (!STREAM_EVENTS.includes(name) || !/^[0-9]{1,16}$/.test(lastEventId ?? "")) return null;
  const id = Number(lastEventId);
  if (!isId(id) || data === undefined) return null;
  try {
    return { kind: "event", id, name, data: JSON.parse(data) as unknown };
  } catch {
    return null;
  }
}

type Listener = (payload: unknown) => void;

/** The listeners of a tab, and the id of the last event they were given. */
export class EventBus {
  lastId = 0;
  private readonly listeners = new Map<string, Set<Listener>>();

  /** Returns what unsubscribes. The same function twice is one listener. */
  subscribe(name: string, listener: Listener): () => void {
    let set = this.listeners.get(name);
    if (!set) this.listeners.set(name, (set = new Set()));
    set.add(listener);
    return () => {
      set.delete(listener);
    };
  }

  /** True if a listener hears the stream's events. */
  get listening(): boolean {
    return STREAM_EVENTS.some((name) => (this.listeners.get(name)?.size ?? 0) > 0);
  }

  /** Delivers an event not heard yet. A reset forgets the ids and delivers nothing. */
  receive(message: EventMessage): boolean {
    if (message.kind === "reset") {
      this.lastId = 0;
      return false;
    }
    if (message.id <= this.lastId) return false;
    this.lastId = message.id;
    for (const listener of [...(this.listeners.get(message.name) ?? [])]) {
      try {
        listener(message.data);
      } catch (error) {
        // One failing listener does not take the others' event.
        console.error("an event listener failed", error instanceof Error ? error.message : String(error));
      }
    }
    return true;
  }
}

export interface ChannelLike {
  post(message: EventMessage): void;
  listen(handler: (raw: unknown) => void): void;
}

export interface StreamLike {
  listen(type: string, handler: (event: { data?: string; lastEventId?: string }) => void): void;
  close(): void;
  /** The browser gave up on it (no automatic retry follows). */
  readonly closed: boolean;
}

export interface EventsEnv {
  /** navigator.locks; null where there is none: then every tab opens a stream. */
  locks: { request(name: string, callback: () => Promise<void>): Promise<unknown> } | null;
  openChannel(): ChannelLike | null;
  openStream(url: string): StreamLike;
  later(callback: () => void, ms: number): void;
}

/** The time before a stream the browser gave up on is opened again. */
export const RETRY_MS = 5000;

export interface Events {
  readonly bus: EventBus;
  subscribe(name: string, listener: Listener): () => void;
}

/**
 * The events of this tab. The first listener of a stream event starts the work
 * (the channel, the lock, the stream); a tab that listens to nothing opens
 * nothing.
 */
export function createEvents(env: EventsEnv): Events {
  const bus = new EventBus();
  let started = false;
  let channel: ChannelLike | null = null;

  const apply = (message: EventMessage, relay: boolean) => {
    const delivered = bus.receive(message);
    if (relay && (message.kind === "reset" || delivered)) channel?.post(message);
  };

  const lead = () => {
    const connect = () => {
      const url = bus.lastId > 0 ? `/events?after=${bus.lastId}` : "/events";
      const stream = env.openStream(url);
      stream.listen("reset", () => apply({ kind: "reset" }, true));
      for (const name of STREAM_EVENTS) {
        stream.listen(name, (event) => {
          const message = parseStreamEvent(name, event.lastEventId, event.data);
          if (message) apply(message, true);
        });
      }
      stream.listen("error", () => {
        if (!stream.closed) return; // the browser reconnects with the last id itself
        stream.close();
        env.later(connect, RETRY_MS);
      });
    };
    connect();
  };

  const start = () => {
    started = true;
    channel = env.openChannel();
    channel?.listen((raw) => {
      const message = parseMessage(raw);
      if (message) apply(message, false);
    });
    if (env.locks) {
      // Held until the tab is gone: the next waiting tab then takes over.
      void env.locks.request(LOCK_NAME, () => {
        lead();
        return new Promise<void>(() => {});
      });
    } else {
      lead();
    }
  };

  return {
    bus,
    subscribe(name, listener) {
      const stop = bus.subscribe(name, listener);
      if (!started && STREAM_EVENTS.includes(name)) start();
      return stop;
    },
  };
}

/** The browser's parts. Looked up when needed, not when the module loads. */
export function browserEnv(): EventsEnv {
  return {
    locks: typeof navigator !== "undefined" && navigator.locks ? navigator.locks : null,
    openChannel() {
      if (typeof BroadcastChannel === "undefined") return null;
      const channel = new BroadcastChannel(CHANNEL_NAME);
      return {
        post: (message) => channel.postMessage(message),
        listen: (handler) => {
          channel.onmessage = (event) => handler(event.data);
        },
      };
    },
    openStream(url) {
      const source = new EventSource(url, { withCredentials: false });
      return {
        listen: (type, handler) => source.addEventListener(type, (event) => handler(event as MessageEvent<string>)),
        close: () => source.close(),
        get closed() {
          return source.readyState === EventSource.CLOSED;
        },
      };
    },
    later: (callback, ms) => {
      setTimeout(callback, ms);
    },
  };
}
