import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { createClient } from "./client.ts";
import { createEvents } from "./events.ts";
import { bind, createRuntime, event, installDropGuard, onFileDrop, type RuntimeDeps } from "./runtime.ts";
import { CallError, rpcCall, type FetchFn } from "./rpc.ts";
import { STREAM_EVENTS } from "./events.ts";
import { createDrops } from "./upload.ts";

// The module the bundle replaces has the types of mygo-runtime: this does not
// compile (make typecheck) when one of them drifts.
const sameBind: typeof import("mygo-runtime").bind = bind;
const sameEvent: typeof import("mygo-runtime").event = event;
const sameOnFileDrop: typeof import("mygo-runtime").onFileDrop = onFileDrop;

const split: { client: string[]; events: Record<string, string> } = JSON.parse(
  readFileSync(join(import.meta.dir, "../../rpc-split.json"), "utf8"),
);

function runtimeWith(fetchFn: FetchFn, overrides: Partial<RuntimeDeps> = {}) {
  const opened: string[] = [];
  const deps: RuntimeDeps = {
    call: (method, args, options) => rpcCall(method, args, options, fetchFn),
    client: createClient({ openTab: (path) => void opened.push(path), writeText: async () => {}, pickFiles: async () => [] }),
    events: createEvents({
      locks: null,
      openChannel: () => null,
      openStream: () => ({ listen() {}, close() {}, closed: false }),
      later() {},
    }),
    onFileDrop: () => () => {},
    ...overrides,
  };
  return { runtime: createRuntime(deps), opened };
}

describe("the runtime has mygo-runtime's types", () => {
  test("the exports exist", () => {
    expect([typeof sameBind, typeof sameEvent, typeof sameOnFileDrop]).toEqual(["function", "function", "function"]);
  });
});

describe("bind", () => {
  test("sends the mapper's argument array to the server", async () => {
    const calls: { url: string; body: unknown }[] = [];
    const { runtime } = runtimeWith(async (url, init) => {
      calls.push({ url, body: JSON.parse(String(init.body)) });
      return new Response("[1,2]");
    });
    const entries = runtime.bind<[string, number, number], number[]>("Sessions.Entries", (file, from, count) => [file, from, count]);
    expect(await entries("f.jsonl", 10, 50)).toEqual([1, 2]);
    const rename = runtime.bind<[string, ...string[]], void>("X.Y", (id, ...rest) => [id, ...rest]);
    await rename("a", "b", "c");
    expect(calls).toEqual([
      { url: "/rpc/Sessions/Entries", body: ["f.jsonl", 10, 50] },
      { url: "/rpc/X/Y", body: ["a", "b", "c"] },
    ]);
  });

  test("with({ signal }) passes the signal to the fetch, and aborting rejects with its reason", async () => {
    let seen: AbortSignal | null | undefined;
    const { runtime } = runtimeWith(
      (_url, init) =>
        new Promise((_resolve, reject) => {
          seen = init.signal;
          init.signal?.addEventListener("abort", () => reject(init.signal?.reason));
        }),
    );
    const create = runtime.bind<[string], string>("Insights.Create", (file) => [file]);
    const controller = new AbortController();
    const pending = create.with({ signal: controller.signal })("f").catch((e: unknown) => e);
    controller.abort(new Error("canceled"));
    expect(seen).toBe(controller.signal);
    expect(((await pending) as Error).message).toBe("canceled");
  });

  test("an error reply rejects with a CallError of the method and the server's text", async () => {
    const { runtime } = runtimeWith(async () => new Response('{"error":"no such session"}', { status: 422 }));
    const error = (await runtime.bind<[string], string>("Sessions.Detail", (f) => [f])("x").catch((e: unknown) => e)) as CallError;
    expect(error).toBeInstanceOf(Error);
    expect(error.name).toBe("CallError");
    expect(error.method).toBe("Sessions.Detail");
    expect(error.message).toBe("no such session");
  });

  test("the methods that run in the browser are exactly rpc-split.json's \"client\"", () => {
    expect(Object.keys(createClient()).sort()).toEqual([...split.client].sort());
  });

  test("a client method never reaches the server", async () => {
    let fetched = 0;
    const { runtime, opened } = runtimeWith(async () => {
      fetched++;
      return new Response("null");
    });
    await runtime.bind<[string], void>("AppInfo.OpenWindow", (route) => [route])("/s/x");
    expect(opened).toEqual(["/s/x"]);
    expect(fetched).toBe(0);
  });

  test("nothing is awaited before openTab: the tab opens before the call returns", () => {
    const { runtime, opened } = runtimeWith(async () => new Response("null"));
    const openWindow = runtime.bind<[string], void>("AppInfo.OpenWindow", (route) => [route]);
    void openWindow("/artifacts/spike");
    expect(opened).toEqual(["/artifacts/spike"]);
    const artifact = runtime.bind<[string, ...string[]], void>("Artifacts.OpenWindow", (id, ...rel) => [id, ...rel]);
    void artifact.with({})("spike", "index.html");
    expect(opened).toEqual(["/artifacts/spike", "/open/artifact/spike?file=index.html"]);
  });

  test("Artifacts.Release is a server call: it sends the paths of the choice that is given up", async () => {
    expect(split.client).not.toContain("Artifacts.Release");
    const calls: { url: string; body: unknown }[] = [];
    const { runtime, opened } = runtimeWith(async (url, init) => {
      calls.push({ url, body: JSON.parse(String(init.body)) });
      return new Response("null");
    });
    await runtime.bind<[string[]], void>("Artifacts.Release", (paths) => [paths])(["/data/uploads/ab/site"]);
    expect(calls).toEqual([{ url: "/rpc/Artifacts/Release", body: [["/data/uploads/ab/site"]] }]);
    expect(opened).toEqual([]);
  });

  test("a method named like an Object property goes to the server", async () => {
    const urls: string[] = [];
    const { runtime } = runtimeWith(async (url) => {
      urls.push(url);
      return new Response("null");
    });
    await runtime.bind<[], void>("constructor.toString", () => [])();
    expect(urls).toEqual(["/rpc/constructor/toString"]);
  });
});

describe("event", () => {
  test("the stream events are exactly rpc-split.json's \"sse\" events", () => {
    const sse = Object.entries(split.events).filter(([, how]) => how === "sse").map(([name]) => name);
    expect([...STREAM_EVENTS].sort()).toEqual(sse.sort());
  });

  test("an event that never comes (HistoryStep) has a listener that never fires", () => {
    const { runtime } = runtimeWith(async () => new Response("null"));
    const stop = runtime.event<number>("HistoryStep").on(() => {
      throw new Error("must not run");
    });
    expect(typeof stop).toBe("function");
    stop();
  });

  test("on and once deliver the stream's events", () => {
    const events = createEvents({
      locks: null,
      openChannel: () => null,
      openStream: () => ({ listen() {}, close() {}, closed: false }),
      later() {},
    });
    const { runtime } = runtimeWith(async () => new Response("null"), { events });
    const progress = runtime.event<{ state: string }>("InsightProgress");
    expect(progress.name).toBe("InsightProgress");
    const all: string[] = [];
    const first: string[] = [];
    const stop = progress.on((p) => all.push(p.state));
    progress.once((p) => first.push(p.state));
    events.bus.receive({ kind: "event", id: 1, name: "InsightProgress", data: { state: "running" } });
    events.bus.receive({ kind: "event", id: 2, name: "InsightProgress", data: { state: "done" } });
    stop();
    events.bus.receive({ kind: "event", id: 3, name: "InsightProgress", data: { state: "late" } });
    expect(all).toEqual(["running", "done"]);
    expect(first).toEqual(["running"]);
  });
});

describe("onFileDrop", () => {
  test("registers with the drops of the page, and unregisters", () => {
    const drops = createDrops({ upload: async () => "/data/uploads/ab/x" });
    const { runtime } = runtimeWith(async () => new Response("null"), { onFileDrop: drops.subscribe });
    const got: string[][] = [];
    const stop = runtime.onFileDrop(({ paths }) => got.push(paths));
    return drops
      .handle({ clientX: 1, clientY: 2, dataTransfer: { types: ["Files"], items: [{ kind: "file", webkitGetAsEntry: () => ({ isFile: true, isDirectory: false, name: "a.md", file: (ok) => ok(new File(["# a"], "a.md")) }) }] } })
      .then(async () => {
        expect(got).toEqual([["/data/uploads/ab/x"]]);
        stop();
        await drops.handle({ clientX: 1, clientY: 2, dataTransfer: { types: ["Files"], files: [new File(["x"], "b.md")] } });
        expect(got).toHaveLength(1);
      });
  });

  test("a drag or drop of files is cancelled on the document, other drags are not", () => {
    const target = new EventTarget();
    installDropGuard(target);
    const fire = (type: string, types: string[]) => {
      const event = Object.assign(new Event(type, { cancelable: true }), { dataTransfer: { types } });
      target.dispatchEvent(event);
      return event.defaultPrevented;
    };
    expect(fire("dragover", ["Files"])).toBe(true);
    expect(fire("drop", ["text/plain", "Files"])).toBe(true);
    expect(fire("dragover", ["text/plain"])).toBe(false);
    expect(fire("drop", [])).toBe(false);
  });
});
