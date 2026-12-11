import { describe, expect, test } from "bun:test";
import {
  createEvents,
  EventBus,
  LOCK_NAME,
  parseMessage,
  parseStreamEvent,
  RETRY_MS,
  type ChannelLike,
  type EventMessage,
  type EventsEnv,
  type StreamLike,
} from "./events.ts";

const event = (id: number, data: unknown = { file: "f", kind: "k", state: "running" }): EventMessage => ({
  kind: "event",
  id,
  name: "InsightProgress",
  data,
});

describe("messages", () => {
  test("accepts exactly the shapes it posts", () => {
    expect(parseMessage(event(3))).toEqual(event(3));
    expect(parseMessage({ kind: "reset" })).toEqual({ kind: "reset" });
  });

  test("ignores everything else", () => {
    for (const value of [
      null,
      "x",
      [],
      {},
      { kind: "reset", extra: 1 },
      { kind: "event", id: 1, name: "InsightProgress" },
      { kind: "event", id: 0, name: "InsightProgress", data: 1 },
      { kind: "event", id: -1, name: "InsightProgress", data: 1 },
      { kind: "event", id: 1.5, name: "InsightProgress", data: 1 },
      { kind: "event", id: "1", name: "InsightProgress", data: 1 },
      { kind: "event", id: 1, name: "HistoryStep", data: 1 },
      { kind: "event", id: 1, name: "InsightProgress", data: 1, extra: 1 },
    ]) {
      expect([value, parseMessage(value)]).toEqual([value, null]);
    }
  });

  test("accepts the ids of a server that starts them at its start time", () => {
    const id = 1_797_000_000_000 * 1024; // 16 digits, below 2^53
    expect(parseStreamEvent("InsightProgress", String(id + 1), "{}")).toEqual(event(id + 1, {}));
    expect(parseStreamEvent("InsightProgress", "12345678901234567", "{}")).toBeNull();
  });

  test("a restarted server's events are delivered after its reset", () => {
    const bus = new EventBus();
    const seen: unknown[] = [];
    bus.subscribe("InsightProgress", (p) => seen.push(p));
    const oldRun = 1_797_000_000_000 * 1024;
    const newRun = 1_797_000_600_000 * 1024;
    expect(bus.receive(event(oldRun + 50, "old"))).toBe(true);
    expect(bus.receive({ kind: "reset" })).toBe(false); // the server's answer to after=oldRun+50
    expect(bus.receive(event(newRun + 1, "new"))).toBe(true);
    expect(seen).toEqual(["old", "new"]);
  });

  test("a stream event needs its id and its JSON", () => {
    expect(parseStreamEvent("InsightProgress", "7", '{"a":1}')).toEqual(event(7, { a: 1 }));
    for (const [name, id, data] of [
      ["InsightProgress", "", "{}"],
      ["InsightProgress", "0", "{}"],
      ["InsightProgress", "x", "{}"],
      ["InsightProgress", "1", "{"],
      ["InsightProgress", "1", undefined],
      ["Other", "1", "{}"],
    ] as const) {
      expect([name, id, data, parseStreamEvent(name, id, data)]).toEqual([name, id, data, null]);
    }
  });
});

describe("EventBus", () => {
  test("delivers an event once, in id order, and tracks the last id", () => {
    const bus = new EventBus();
    const got: unknown[] = [];
    bus.subscribe("InsightProgress", (p) => got.push(p));
    expect(bus.receive(event(1, "a"))).toBe(true);
    expect(bus.receive(event(1, "a"))).toBe(false);
    expect(bus.receive(event(3, "c"))).toBe(true);
    expect(bus.receive(event(2, "b"))).toBe(false);
    expect(got).toEqual(["a", "c"]);
    expect(bus.lastId).toBe(3);
  });

  test("a reset forgets the ids and delivers nothing", () => {
    const bus = new EventBus();
    const got: unknown[] = [];
    bus.subscribe("InsightProgress", (p) => got.push(p));
    bus.receive(event(9, "a"));
    expect(bus.receive({ kind: "reset" })).toBe(false);
    expect(bus.lastId).toBe(0);
    bus.receive(event(1, "b")); // a restarted server counts from 1
    expect(got).toEqual(["a", "b"]);
  });

  test("unsubscribing stops delivery; a failing listener does not stop the others", () => {
    const bus = new EventBus();
    const got: unknown[] = [];
    const stop = bus.subscribe("InsightProgress", (p) => got.push(["one", p]));
    bus.subscribe("InsightProgress", () => {
      throw new Error("boom");
    });
    bus.subscribe("InsightProgress", (p) => got.push(["three", p]));
    const log = console.error;
    console.error = () => {};
    try {
      bus.receive(event(1, "x"));
      stop();
      bus.receive(event(2, "y"));
    } finally {
      console.error = log;
    }
    expect(got).toEqual([["one", "x"], ["three", "x"], ["three", "y"]]);
    expect(bus.listening).toBe(true);
  });
});

// A browser's parts, by hand: one "profile" with several tabs.
class FakeStream implements StreamLike {
  closed = false;
  isClosedByUs = false;
  private readonly handlers = new Map<string, (e: { data?: string; lastEventId?: string }) => void>();
  constructor(readonly url: string) {}
  listen(type: string, handler: (e: { data?: string; lastEventId?: string }) => void) {
    this.handlers.set(type, handler);
  }
  close() {
    this.isClosedByUs = true;
  }
  emit(type: string, e: { data?: string; lastEventId?: string } = {}) {
    this.handlers.get(type)?.(e);
  }
}

class Profile {
  lockHolder: object | null = null;
  readonly waiting: (() => void)[] = [];
  readonly channels = new Set<(raw: unknown) => void>();
  readonly streams: FakeStream[] = [];
  readonly timers: [() => void, number][] = [];

  tab(options: { locks?: boolean } = {}): { env: EventsEnv; posted: EventMessage[] } {
    const posted: EventMessage[] = [];
    let mine: ((raw: unknown) => void) | undefined;
    const env: EventsEnv = {
      locks:
        options.locks === false
          ? null
          : {
              request: (name, callback) => {
                expect(name).toBe(LOCK_NAME);
                const run = () => {
                  this.lockHolder = env;
                  void callback();
                };
                if (this.lockHolder === null) run();
                else this.waiting.push(run);
                return new Promise(() => {});
              },
            },
      openChannel: () =>
        ({
          post: (message) => {
            posted.push(message);
            for (const other of this.channels) if (other !== mine) other(structuredClone(message));
          },
          listen: (handler) => {
            mine = handler;
            this.channels.add(handler);
          },
        }) satisfies ChannelLike,
      openStream: (url) => {
        const stream = new FakeStream(url);
        this.streams.push(stream);
        return stream;
      },
      later: (callback, ms) => void this.timers.push([callback, ms]),
    };
    return { env, posted };
  }

  /** The tab holding the lock goes away: its channel stops, the next tab leads. */
  leave(handler: (raw: unknown) => void) {
    this.channels.delete(handler);
    this.lockHolder = null;
    this.waiting.shift()?.();
  }
}

const frame = (id: number, data: string) => ({ lastEventId: String(id), data });

describe("events across tabs", () => {
  test("opens nothing until a listener asks for a stream event", () => {
    const profile = new Profile();
    const { env } = profile.tab();
    const events = createEvents(env);
    events.subscribe("HistoryStep", () => {});
    expect(profile.streams).toEqual([]);
    expect(profile.channels.size).toBe(0);
  });

  test("one stream for the profile: the leader relays to the other tabs and delivers itself", () => {
    const profile = new Profile();
    const a = createEvents(profile.tab().env);
    const b = createEvents(profile.tab().env);
    const gotA: unknown[] = [];
    const gotB: unknown[] = [];
    a.subscribe("InsightProgress", (p) => gotA.push(p));
    b.subscribe("InsightProgress", (p) => gotB.push(p));
    expect(profile.streams).toHaveLength(1); // the second tab waits for the lock
    expect(profile.streams[0]!.url).toBe("/events");

    profile.streams[0]!.emit("InsightProgress", frame(1, '{"state":"running"}'));
    expect(gotA).toEqual([{ state: "running" }]);
    expect(gotB).toEqual([{ state: "running" }]);
  });

  test("a hand-over asks for what came after the last id heard, and loses nothing", () => {
    const profile = new Profile();
    const leader = profile.tab();
    const a = createEvents(leader.env);
    const b = createEvents(profile.tab().env);
    const gotB: unknown[] = [];
    a.subscribe("InsightProgress", () => {});
    b.subscribe("InsightProgress", (p) => gotB.push(p));
    profile.streams[0]!.emit("InsightProgress", frame(1, '"one"'));
    profile.streams[0]!.emit("InsightProgress", frame(2, '"two"'));

    // The leader goes away; B takes the lock and starts after id 2.
    const handler = [...profile.channels][0]!;
    profile.leave(handler);
    expect(profile.streams).toHaveLength(2);
    expect(profile.streams[1]!.url).toBe("/events?after=2");
    // The server replays 2 (already heard) and 3: only 3 is new.
    profile.streams[1]!.emit("InsightProgress", frame(2, '"two"'));
    profile.streams[1]!.emit("InsightProgress", frame(3, '"three"'));
    expect(gotB).toEqual(["one", "two", "three"]);
  });

  test("a reset makes every tab forget its ids", () => {
    const profile = new Profile();
    const a = createEvents(profile.tab().env);
    const b = createEvents(profile.tab().env);
    const gotB: unknown[] = [];
    a.subscribe("InsightProgress", () => {});
    b.subscribe("InsightProgress", (p) => gotB.push(p));
    profile.streams[0]!.emit("InsightProgress", frame(40, '"old"'));
    expect(b.bus.lastId).toBe(40);
    profile.streams[0]!.emit("reset");
    expect(a.bus.lastId).toBe(0);
    expect(b.bus.lastId).toBe(0);
    profile.streams[0]!.emit("InsightProgress", frame(1, '"new"'));
    expect(gotB).toEqual(["old", "new"]);
  });

  test("a message that is not one of ours is ignored", () => {
    const profile = new Profile();
    const a = createEvents(profile.tab().env);
    const got: unknown[] = [];
    a.subscribe("InsightProgress", (p) => got.push(p));
    for (const raw of [{ kind: "event", id: 1, name: "Other", data: 1 }, "x", null, { kind: "reset", x: 1 }]) {
      for (const handler of profile.channels) handler(raw);
    }
    expect(got).toEqual([]);
    expect(a.bus.lastId).toBe(0);
  });

  test("a stream the browser gave up on is opened again later, from the last id", () => {
    const profile = new Profile();
    const a = createEvents(profile.tab().env);
    a.subscribe("InsightProgress", () => {});
    const first = profile.streams[0]!;
    first.emit("InsightProgress", frame(5, "1"));
    first.emit("error"); // still trying: nothing to do
    expect(profile.timers).toEqual([]);
    first.closed = true;
    first.emit("error");
    expect(first.isClosedByUs).toBe(true);
    expect(profile.timers).toHaveLength(1);
    expect(profile.timers[0]![1]).toBe(RETRY_MS);
    profile.timers[0]![0]();
    expect(profile.streams[1]!.url).toBe("/events?after=5");
  });

  test("without Web Locks every tab opens its own stream", () => {
    const profile = new Profile();
    createEvents(profile.tab({ locks: false }).env).subscribe("InsightProgress", () => {});
    createEvents(profile.tab({ locks: false }).env).subscribe("InsightProgress", () => {});
    expect(profile.streams).toHaveLength(2);
  });

  test("a tab's own relay is not heard twice", () => {
    const profile = new Profile();
    const leader = profile.tab();
    const a = createEvents(leader.env);
    const got: unknown[] = [];
    a.subscribe("InsightProgress", (p) => got.push(p));
    profile.streams[0]!.emit("InsightProgress", frame(1, '"x"'));
    expect(got).toEqual(["x"]);
    expect(leader.posted).toEqual([event(1, "x")]);
  });
});
