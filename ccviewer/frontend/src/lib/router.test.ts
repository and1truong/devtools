import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import {
  artifactNewPath,
  artifactPath,
  artifactsPath,
  artifactTrashPath,
  type BrowserWindow,
  createNavigationTokens,
  createRouter,
  REPLACE_GAP_MS,
  legacyHashPath,
  type LinkClick,
  linkAction,
  messagePath,
  navSection,
  parseRoute,
  type Route,
  screenKey,
  sessionPath,
  sessionsPath,
} from "./router.ts";

const builders = {
  sessions: sessionsPath,
  session: sessionPath,
  message: messagePath,
  artifacts: artifactsPath,
  artifactNew: artifactNewPath,
  artifactTrash: artifactTrashPath,
  artifact: artifactPath,
} as Record<string, (...args: unknown[]) => string | null>;

// Shared with internal/app/spa_test.go, which serves every path through MyGo.
const samples: { builder: string; args: unknown[]; path: string }[] = JSON.parse(
  readFileSync(join(import.meta.dir, "../../../testdata/routes.json"), "utf8"),
);

const parse = (path: string) => {
  const url = new URL(path, "http://app.invalid");
  return parseRoute(url.pathname, url.search);
};

// The invariant of every route: MyGo's file server must see no extension.
function expectNoDotInLastSegment(path: string) {
  const pathname = decodeURIComponent(new URL(path, "http://app.invalid").pathname);
  expect(pathname.split("/").at(-1)).not.toContain(".");
}

describe("builders", () => {
  test("the samples cover every builder", () => {
    expect(new Set(samples.map((s) => s.builder))).toEqual(new Set(Object.keys(builders)));
  });

  test.each(samples)("$builder gives $path", ({ builder, args, path }) => {
    expect(builders[builder]!(...args)).toBe(path);
    expectNoDotInLastSegment(path);
  });

  test("no route has a dot in its last segment, whatever the ids and directories", () => {
    const dirs = ["", "p/", "a.b/", "a/b.c/", "..hidden/", "x.jsonl/", "-Users-me-my.app/", "a-b_c/d.e.f/g/"];
    for (const dir of dirs) {
      for (const id of ["a", "A-1_b", "9c1e6d2a-0b3f-4c7e-9a51-2f6d8e4b7c10", "x".repeat(100)]) {
        const file = `${dir}${id}.jsonl`;
        for (const path of [sessionPath("claude", file)!, messagePath("claude", file, id)!]) {
          expectNoDotInLastSegment(path);
          expect(path.split("/").length).toBeLessThanOrEqual(5); // one session segment
        }
        expect(parse(sessionPath("claude", file)!)).toEqual({ route: { page: "session", source: "claude", file } });
        expect(parse(messagePath("claude", file, id)!)).toEqual({ route: { page: "message", source: "claude", file, messageId: id } });
      }
    }
  });

  test("a file that is not a session has no route", () => {
    const files = ["", "a", "a.json", "a.JSONL", ".jsonl", "d/.jsonl", "a.b.jsonl", "d/a b.jsonl"];
    for (const file of [...files, "x".repeat(101) + ".jsonl", "\ud800/a.jsonl"]) {
      expect(sessionPath("claude", file)).toBeNull();
      expect(messagePath("claude", file, "m1")).toBeNull();
    }
  });

  test("ids that would not make a route are refused", () => {
    for (const id of ["", "a.b", "a/b", "a b", ".."]) expect(messagePath("claude", "d/a.jsonl", id)).toBeNull();
    for (const id of ["", "new", "trash", "a.html", "-a", "a-", "A", "a_b", "a/b", "x".repeat(65)]) {
      expect(artifactPath(id)).toBeNull();
    }
    expect(artifactPath("x".repeat(64))).not.toBeNull();
  });
});

describe("parseRoute", () => {
  const sessions: Route = { page: "sessions", source: "claude", query: {} };

  test("reads back what the builders give", () => {
    expect(parse("/?week=2026-W49&tag=v1.2&project=my.app&show=named").route).toEqual({
      page: "sessions",
      source: "claude",
      query: { week: "2026-W49", tag: "v1.2", project: "my.app", show: "named" },
    });
    expect(parse(sessionsPath("claude", { week: "all", project: "a b/c&d" })).route).toEqual({
      page: "sessions",
      source: "claude",
      query: { week: "all", project: "a b/c&d" },
    });
    expect(parse(artifactsPath("a b", ["x.y", "z"])).route).toEqual({ page: "artifacts", q: "a b", tags: ["x.y", "z"] });
    expect(parse("/artifacts/").route).toEqual({ page: "artifacts", q: "", tags: [] });
    expect(parse("/artifacts/new").route).toEqual({ page: "artifact-new" });
    expect(parse("/artifacts/trash").route).toEqual({ page: "artifact-trash" });
    expect(parse("/artifacts/spike").route).toEqual({ page: "artifact", id: "spike" });
  });

  test("drops filter values that mean nothing", () => {
    expect(parse("/?week=2025-W53&show=all&tag=&project=").route).toEqual(sessions);
  });

  test("shows the session list for anything unknown", () => {
    for (const path of [
      "/budget",
      "/library",
      "/index.html",
      "/s",
      "/s/",
      "/s/%zz",
      "/s/a.b",
      "/s/a/b",
      "/s/a/m",
      "/s/a/x/y",
      "/s/a/m/b.c",
      "/s/a/m/b/c",
      "/artifacts/a.b",
      "/artifacts/spike/edit",
    ]) {
      expect(parseRoute(path)).toEqual({ route: sessions });
    }
  });

  test("accepts a legacy route ending in .jsonl and says where it moved", () => {
    expect(parseRoute("/s/my.app%2Fid.jsonl")).toEqual({
      route: { page: "session", source: "claude", file: "my.app/id.jsonl" },
      canonical: "/s/my.app%2Fid",
    });
    expect(parseRoute("/s/id.jsonl/m/m1")).toEqual({
      route: { page: "message", source: "claude", file: "id.jsonl", messageId: "m1" },
      canonical: "/s/id/m/m1",
    });
  });

  test("screens and nav sections", () => {
    expect(screenKey({ page: "sessions", source: "claude", query: { tag: "a" } })).toBe(screenKey(sessions));
    expect(screenKey({ page: "sessions", source: "devin", query: {} })).not.toBe(screenKey(sessions));
    expect(screenKey({ page: "session", source: "claude", file: "a.jsonl" })).not.toBe(
      screenKey({ page: "session", source: "claude", file: "b.jsonl" }),
    );
    expect(navSection(sessions)).toBe("sessions");
    expect(navSection({ page: "message", source: "claude", file: "a.jsonl", messageId: "m" })).toBe("sessions");
    for (const page of ["artifact-new", "artifact-trash"] as const) expect(navSection({ page })).toBe("artifacts");
    expect(navSection({ page: "artifact", id: "x" })).toBe("artifacts");
  });
});

describe("legacyHashPath", () => {
  test("converts the old forms", () => {
    expect(legacyHashPath("#/artifacts/trash")).toBe("/artifacts/trash");
    expect(legacyHashPath("#/budget")).toBe("/budget");
    expect(legacyHashPath("#/?tag=x")).toBe("/?tag=x");
    expect(legacyHashPath("#/s/d%2Fid.jsonl")).toBe("/s/d%2Fid");
    expect(legacyHashPath("#my.app/id.jsonl")).toBe("/s/my.app%2Fid");
    expect(legacyHashPath("#my.app%2Fid.jsonl")).toBe("/s/my.app%2Fid");
  });

  test("leaves other fragments", () => {
    for (const hash of ["", "#", "#h-intro", "#%zz", "#a.b.jsonl"]) expect(legacyHashPath(hash)).toBeNull();
    expect(legacyHashPath("#//example.com/x")).toBe("/");
    expect(legacyHashPath("#/\\example.com")).toBe("/");
  });
});

test("a navigation token is good until the next screen", () => {
  const tokens = createNavigationTokens();
  const first = tokens.take();
  const same = tokens.take();
  expect(first()).toBe(true);
  tokens.advance();
  expect(first()).toBe(false);
  expect(same()).toBe(false);
  expect(tokens.take()()).toBe(true);
});

function fakeWindow(start: string) {
  const log: string[] = [];
  const listeners: (() => void)[] = [];
  const stack = [start];
  const win: BrowserWindow & { back(): void; log: string[] } = {
    log,
    location: { pathname: "", search: "", hash: "" },
    history: {
      pushState(_data, _unused, url) {
        log.push(`push ${url}`);
        stack.push(url);
        show(url);
      },
      replaceState(_data, _unused, url) {
        log.push(`replace ${url}`);
        stack[stack.length - 1] = url;
        show(url);
      },
    },
    addEventListener: (_type, listener) => void listeners.push(listener),
    back() {
      stack.pop();
      show(stack.at(-1)!);
      for (const listener of listeners) listener();
    },
  };
  function show(url: string) {
    const parsed = new URL(url, "http://app.invalid");
    win.location = { pathname: parsed.pathname, search: parsed.search, hash: parsed.hash };
  }
  show(start);
  return win;
}

describe("createRouter", () => {
  test("converts a legacy hash once, when the page opens", () => {
    const win = fakeWindow("/#d/id.jsonl");
    const router = createRouter(win);
    expect(router.location().route).toEqual({ page: "session", source: "claude", file: "d/id.jsonl" });
    expect(win.log).toEqual(["replace /s/d%2Fid"]);
    router.navigate("/artifacts#d/id.jsonl");
    expect(router.location().route.page).toBe("artifacts");
  });

  test("rewrites a legacy .jsonl route with replaceState", () => {
    const win = fakeWindow("/s/id.jsonl");
    const router = createRouter(win);
    expect(win.log).toEqual(["replace /s/id"]);
    expect(router.location().path).toBe("/s/id");

    router.navigate("/s/other.jsonl");
    expect(win.log.slice(1)).toEqual(["push /s/other.jsonl", "replace /s/other"]);
    expect(router.location().route).toEqual({ page: "session", source: "claude", file: "other.jsonl" });
    win.back();
    expect(router.location().route).toEqual({ page: "session", source: "claude", file: "id.jsonl" });
  });

  test("navigates, goes back and tells of other screens only", () => {
    const win = fakeWindow("/");
    const router = createRouter(win);
    const events: string[] = [];
    router.onScreenChange(() => events.push("screen"));
    router.subscribe(() => events.push("change"));
    const before = router.location();
    expect(router.location()).toBe(before);

    const current = router.tokens.take();
    router.replace("/?tag=a");
    expect(events).toEqual(["change"]);
    expect(current()).toBe(true);

    events.length = 0;
    router.navigate("/artifacts");
    expect(events).toEqual(["screen", "change"]);
    expect(current()).toBe(false);

    events.length = 0;
    router.navigate("/artifacts"); // already there
    expect(events).toEqual([]);

    win.back();
    expect(events).toEqual(["screen", "change"]);
    expect(router.location().path).toBe("/?tag=a");
  });
});

// A clock that moves only when told to.
function fakeClock() {
  let time = 1000;
  let timers: { at: number; run: () => void }[] = [];
  return {
    now: () => time,
    later(run: () => void, ms: number) {
      const timer = { at: time + ms, run };
      timers.push(timer);
      return () => void (timers = timers.filter((other) => other !== timer));
    },
    pass(ms: number) {
      time += ms;
      const due = timers.filter((timer) => timer.at <= time);
      timers = timers.filter((timer) => timer.at > time);
      for (const timer of due) timer.run();
    },
  };
}

describe("replace, written no more often than the webview takes", () => {
  const setup = () => {
    const win = fakeWindow("/artifacts");
    const clock = fakeClock();
    const router = createRouter(win, clock);
    return { win, clock, router };
  };
  const search = (router: ReturnType<typeof createRouter>) => {
    const { route } = router.location();
    return route.page === "artifacts" ? route.q : null;
  };

  test("shows every change at once and writes the last", () => {
    const { win, clock, router } = setup();
    let seen = 0;
    router.subscribe(() => seen++);
    // 10 seconds of typing, a key every 20 ms.
    for (let i = 0; i < 500; i++) {
      router.replace(`/artifacts?q=${i}`);
      expect(search(router)).toBe(String(i));
      clock.pass(20);
    }
    clock.pass(REPLACE_GAP_MS);
    expect(seen).toBe(500);
    expect(win.log.length).toBeLessThan(100);
    expect(win.log[0]).toBe("replace /artifacts?q=0");
    expect(win.log.at(-1)).toBe("replace /artifacts?q=499");
    expect(win.location.search).toBe("?q=499");
  });

  test("writes what waits before leaving the entry", () => {
    const { win, clock, router } = setup();
    router.replace("/artifacts?q=a");
    router.replace("/artifacts?q=ab");
    router.navigate("/artifacts/trash");
    expect(win.log).toEqual(["replace /artifacts?q=a", "replace /artifacts?q=ab", "push /artifacts/trash"]);
    clock.pass(1000);
    expect(win.log).toHaveLength(3);
    win.back();
    expect(search(router)).toBe("ab");
  });

  test("drops what waits when the history moves", () => {
    const { win, clock, router } = setup();
    router.navigate("/artifacts?q=x");
    router.replace("/artifacts?q=y");
    router.replace("/artifacts?q=yz");
    win.back();
    expect(router.location().path).toBe("/artifacts");
    clock.pass(1000);
    expect(win.location.search).toBe("");
    expect(win.log).toEqual(["push /artifacts?q=x", "replace /artifacts?q=y"]);
  });
});

describe("linkAction", () => {
  const click = (over: Partial<LinkClick>): LinkClick => ({
    href: "/artifacts",
    base: "mygo://localhost/",
    button: 0,
    metaKey: false,
    ctrlKey: false,
    shiftKey: false,
    altKey: false,
    target: "",
    download: false,
    ...over,
  });

  test("a plain click on an internal link stays in the window", () => {
    expect(linkAction(click({}))).toEqual({ kind: "navigate", path: "/artifacts" });
    expect(linkAction(click({ href: "mygo://localhost/s/a%2Fb" }))).toEqual({ kind: "navigate", path: "/s/a%2Fb" });
    expect(linkAction(click({ base: "http://mygo.localhost/x", href: "/?tag=a" }))).toEqual({
      kind: "navigate",
      path: "/?tag=a",
    });
  });

  test("Cmd or Ctrl click opens another app window", () => {
    expect(linkAction(click({ metaKey: true }))).toEqual({ kind: "window", path: "/artifacts" });
    expect(linkAction(click({ ctrlKey: true }))).toEqual({ kind: "window", path: "/artifacts" });
  });

  test("other clicks on internal links are left to the webview", () => {
    for (const over of [{ shiftKey: true }, { altKey: true }, { button: 1 }, { target: "_blank" }, { download: true }]) {
      expect(linkAction(click(over))).toEqual({ kind: "default" });
    }
    expect(linkAction(click({ href: "#h-intro", metaKey: true }))).toEqual({ kind: "default" });
  });

  test("web and mail links go to the system", () => {
    expect(linkAction(click({ href: "https://example.com/a", metaKey: true }))).toEqual({
      kind: "external",
      url: "https://example.com/a",
    });
    expect(linkAction(click({ href: "mailto:a@example.com" })).kind).toBe("external");
    expect(linkAction(click({ href: "//example.com/a", base: "http://mygo.localhost/" })).kind).toBe("external");
  });

  test("nothing else is followed", () => {
    for (const href of [
      "javascript:alert(1)",
      "data:text/html,x",
      "file:///etc/hosts",
      "artifact://files/a/x/",
      "mygo://other/",
      "//example.com/a",
    ]) {
      expect(linkAction(click({ href }))).toEqual({ kind: "block" });
    }
  });
});

describe("the Devin source", () => {
  test("has routes of its own, apart from Claude Code", () => {
    expect(sessionsPath("devin")).toBe("/devin");
    expect(parse(sessionsPath("devin"))).toEqual({ route: { page: "sessions", source: "devin", query: {} } });
    expect(parse("/devin?week=all")).toEqual({
      route: { page: "sessions", source: "devin", query: { week: "all" } },
    });
    expect(sessionPath("devin", "impossible-band")).toBe("/devin/s/impossible-band");
    expect(parse("/devin/s/impossible-band")).toEqual({
      route: { page: "session", source: "devin", file: "impossible-band" },
    });
    expect(parse("/devin/s/impossible-band/m/m1")).toEqual({
      route: { page: "message", source: "devin", file: "impossible-band", messageId: "m1" },
    });
    expect(legacyHashPath("#/devin/s/impossible-band")).toBe("/devin/s/impossible-band");
  });

  test("refuses what is not a Devin session, and has no artifact pages", () => {
    for (const id of ["", "a.jsonl", "a/b", "a.b", "a b", "x".repeat(101)]) {
      expect(sessionPath("devin", id)).toBeNull();
      expect(messagePath("devin", id, "m1")).toBeNull();
    }
    const sessions: Route = { page: "sessions", source: "devin", query: {} };
    for (const path of ["/devin/s/a.jsonl", "/devin/s/a/b", "/devin/artifacts", "/devin/s", "/devin/s/a/m/b.c"]) {
      expect(parse(path)).toEqual({ route: sessions });
    }
    expect(parse("/devin/s/impossible-band").route).not.toEqual(parse("/s/impossible-band").route);
  });
});
