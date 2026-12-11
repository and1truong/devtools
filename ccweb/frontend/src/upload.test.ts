import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { CallError } from "./rpc.ts";
import {
  MAX_BYTES,
  FOLDER_EMPTY,
  NOTHING_CHOSEN,
  TOO_LARGE,
  TOO_MANY_FILES,
  createDrops,
  pickFiles,
  prepareEntry,
  prepareInput,
  sendUpload,
  skippedPart,
  type DropLike,
  type EntryLike,
  type InputLike,
  type Prepared,
} from "./upload.ts";

// The table the import's own rule (Go, skippedPart) is tested against too.
const table: { cases: { path: string; dir: boolean; part: string }[] } = JSON.parse(
  readFileSync(join(import.meta.dir, "../../../core/testdata/skip-cases.json"), "utf8"),
);

describe("the skip rule", () => {
  test("is the table's, case by case", () => {
    expect(table.cases.length).toBeGreaterThanOrEqual(30);
    for (const c of table.cases) expect([c.path, c.dir, skippedPart(c.path, c.dir)]).toEqual([c.path, c.dir, c.part]);
  });

  test("the table has both sides", () => {
    expect(table.cases.filter((c) => c.part === "").length).toBeGreaterThanOrEqual(10);
    expect(table.cases.filter((c) => c.part !== "").length).toBeGreaterThanOrEqual(10);
  });
});

// A File with the path a folder picker gives it.
function picked(path: string, content = "x"): File {
  const file = new File([content], path.split("/").pop()!);
  Object.defineProperty(file, "webkitRelativePath", { value: path });
  return file;
}

const names = (p: Prepared) => p.manifest.files.map((f) => f.path).sort();
const sizes = (p: Prepared) => Object.fromEntries(p.manifest.files.map((f) => [f.path, f.size]));

describe("prepareInput", () => {
  test("a file: its name is the root and the only path", () => {
    const p = prepareInput([new File(["abc"], "page.html")], "file");
    expect(p.manifest).toEqual({ root: "page.html", kind: "file", files: [{ path: "page.html", size: 3 }], dirs: [] });
    expect(p.blobs).toHaveLength(1);
    expect(p.blobs[0]!.size).toBe(3);
  });

  test("a hidden file is not read: size 0", () => {
    const p = prepareInput([new File(["SECRET=1"], ".env")], "file");
    expect(p.manifest.files).toEqual([{ path: ".env", size: 0 }]);
    expect(p.blobs[0]!.size).toBe(0);
  });

  test("a sensitive file is not read either: size 0, whatever its folder", () => {
    for (const name of ["id_rsa", "ID_ED25519.pub", "server.pem", "credentials.json", "prod.env", "terraform.tfstate", "data.sqlite"]) {
      const p = prepareInput([new File(["SECRET"], name)], "file");
      expect(p.manifest.files).toEqual([{ path: name, size: 0 }]);
      expect(p.blobs[0]!.size).toBe(0);
    }
    const p = prepareInput([picked("site/index.html", "<p>"), picked("site/keys/id_rsa", "PRIVATE"), picked("site/credentials.json", "{}"), picked("site/notes.md", "n")], "folder");
    expect(sizes(p)).toEqual({ "index.html": 3, "keys/id_rsa": 0, "credentials.json": 0, "notes.md": 1 });
    expect(p.blobs.map((b) => b.size)).toEqual(p.manifest.files.map((f) => f.size));
  });

  test("a folder: the first segment is the root, paths are relative to it, blobs in manifest order", () => {
    const p = prepareInput([picked("site/index.html", "<p>"), picked("site/css/a/b.css", "p{}"), picked("site/pages/x.html", "x")], "folder");
    expect(p.manifest.root).toBe("site");
    expect(p.manifest.kind).toBe("folder");
    expect(p.manifest.files.map((f) => f.path)).toEqual(["index.html", "css/a/b.css", "pages/x.html"]);
    expect(p.blobs.map((b) => b.size)).toEqual(p.manifest.files.map((f) => f.size));
    expect(p.manifest.dirs).toEqual([]);
  });

  test("hidden directories and node_modules are listed, not sent; hidden files are sent empty", () => {
    const p = prepareInput(
      [
        picked("site/index.html", "<p>"),
        picked("site/node_modules/x/y.js", "1"),
        picked("site/node_modules/z.js", "1"),
        picked("site/.git/config", "[core]"),
        picked("site/.env", "SECRET=1"),
        picked("site/a/node_modules/q.js", "1"),
        picked("site/.well-known/ok.txt", "ok"),
      ],
      "folder",
    );
    expect(names(p)).toEqual([".env", ".well-known/ok.txt", "index.html"]);
    expect(sizes(p)).toEqual({ ".env": 0, ".well-known/ok.txt": 2, "index.html": 3 });
    expect([...p.manifest.dirs].sort()).toEqual([".git", "a/node_modules", "node_modules"]);
    expect(p.blobs.reduce((n, b) => n + b.size, 0)).toBe(5);
  });

  test("nothing chosen, a loose file in folder mode, or two roots are refused", () => {
    for (const files of [[], [new File(["x"], "loose.txt")], [picked("a/x"), picked("b/y")]]) {
      expect(() => prepareInput(files, "folder")).toThrow(CallError);
    }
    expect(() => prepareInput([], "file")).toThrow(NOTHING_CHOSEN);
  });

  test("the import's limits are applied before anything is sent", () => {
    const many = Array.from({ length: 2001 }, (_, i) => picked(`d/f${i}.txt`));
    expect(() => prepareInput(many, "folder")).toThrow(TOO_MANY_FILES);
    expect(prepareInput(many.slice(0, 2000), "folder").manifest.files).toHaveLength(2000);
    const big = (size: number) => Object.defineProperty(picked("d/big.bin"), "size", { value: size });
    expect(() => prepareInput([big(MAX_BYTES + 1)], "folder")).toThrow(TOO_LARGE);
    expect(() => prepareInput([big(MAX_BYTES / 2), Object.defineProperty(picked("d/b.bin"), "size", { value: MAX_BYTES / 2 + 1 })], "folder")).toThrow(TOO_LARGE);
    expect(prepareInput([big(MAX_BYTES)], "folder").manifest.files[0]!.size).toBe(MAX_BYTES);
  });
});

// A fake FileSystemEntry tree.
function fileEntry(name: string, content = "x"): EntryLike {
  return { isFile: true, isDirectory: false, name, file: (ok) => ok(new File([content], name)) };
}
function dirEntry(name: string, children: EntryLike[], batch = 2): EntryLike {
  return {
    isFile: false,
    isDirectory: true,
    name,
    createReader() {
      let at = 0;
      return {
        readEntries(ok) {
          const next = children.slice(at, at + batch);
          at += batch;
          ok(next);
        },
      };
    },
  };
}

describe("prepareEntry", () => {
  test("a dropped file", async () => {
    const p = await prepareEntry(fileEntry("pack.zip", "PK"));
    expect(p.manifest).toEqual({ root: "pack.zip", kind: "file", files: [{ path: "pack.zip", size: 2 }], dirs: [] });
  });

  test("a dropped folder is walked, all batches of each directory, skipped directories not entered", async () => {
    let entered = false;
    const secret: EntryLike = {
      ...dirEntry(".git", []),
      createReader() {
        entered = true;
        return { readEntries: (ok) => ok([]) };
      },
    };
    const p = await prepareEntry(
      dirEntry("site", [
        fileEntry("index.html", "<p>"),
        dirEntry("css", [fileEntry("a.css", "a"), fileEntry("b.css", "bb"), fileEntry("c.css", "ccc"), dirEntry("deep", [fileEntry("d.css", "dddd")])]),
        dirEntry("node_modules", [fileEntry("x.js")]),
        secret,
        fileEntry(".env", "SECRET=1"),
        dirEntry(".well-known", [fileEntry("ok.txt", "ok")]),
      ]),
    );
    expect(p.manifest.root).toBe("site");
    expect(names(p)).toEqual([".env", ".well-known/ok.txt", "css/a.css", "css/b.css", "css/c.css", "css/deep/d.css", "index.html"]);
    expect(sizes(p)[".env"]).toBe(0);
    expect(sizes(p)["css/deep/d.css"]).toBe(4);
    expect([...p.manifest.dirs].sort()).toEqual([".git", "node_modules"]);
    expect(entered).toBe(false);
    expect(p.blobs.map((b) => b.size)).toEqual(p.manifest.files.map((f) => f.size));
  });

  test("a sensitive file of a dropped folder is not opened", async () => {
    let opened = 0;
    const key: EntryLike = { ...fileEntry("id_rsa", "PRIVATE"), file: (ok) => (opened++, ok(new File(["PRIVATE"], "id_rsa"))) };
    const p = await prepareEntry(dirEntry("site", [fileEntry("index.html", "<p>"), dirEntry("ssh", [key]), fileEntry("prod.env", "K=1")]));
    expect(sizes(p)).toEqual({ "index.html": 3, "ssh/id_rsa": 0, "prod.env": 0 });
    expect(opened).toBe(0);
    expect(p.blobs.map((b) => b.size)).toEqual(p.manifest.files.map((f) => f.size));
  });

  test("limits and read errors", async () => {
    const many = dirEntry("d", Array.from({ length: 2001 }, (_, i) => fileEntry(`f${i}`, "")), 500);
    await expect(prepareEntry(many)).rejects.toThrow(TOO_MANY_FILES);
    const failing: EntryLike = { ...fileEntry("x.html"), file: (_ok, fail) => fail(new Error("denied")) };
    await expect(prepareEntry(failing)).rejects.toThrow("x.html could not be read");
    const unreadable: EntryLike = { isFile: false, isDirectory: true, name: "d", createReader: () => ({ readEntries: (_ok, fail) => fail(new Error("denied")) }) };
    await expect(prepareEntry(unreadable)).rejects.toThrow("The folder could not be read");
  });
});

describe("sendUpload", () => {
  test("sends the manifest, then one part f per file in order, and gives the path", async () => {
    const prepared = prepareInput([picked("site/a.html", "AAA"), picked("site/b/c.css", "C")], "folder");
    let seen: { url: string; init: RequestInit } | undefined;
    const path = await sendUpload(prepared, "Artifacts.PickFiles", async (url, init) => {
      seen = { url, init };
      return new Response('{"path":"/data/uploads/0123/site"}');
    });
    expect(path).toBe("/data/uploads/0123/site");
    expect(seen!.url).toBe("/upload");
    expect(seen!.init.method).toBe("POST");
    expect(seen!.init.credentials).toBe("same-origin");
    // The browser sets the Content-Type with the boundary.
    expect(seen!.init.headers).toBeUndefined();
    const form = seen!.init.body as FormData;
    const entries = [...form.entries()];
    expect(entries.map(([name]) => name)).toEqual(["manifest", "f", "f"]);
    expect(typeof entries[0]![1]).toBe("string");
    expect(JSON.parse(entries[0]![1] as string)).toEqual(prepared.manifest);
    expect(await (entries[1]![1] as unknown as Blob).text()).toBe("AAA");
    expect(await (entries[2]![1] as unknown as Blob).text()).toBe("C");
  });

  test("the parts, as bytes, read back as multipart with the manifest first", async () => {
    const prepared = prepareInput([picked("s/a.txt", "one"), picked("s/.hidden", "no")], "folder");
    let body: FormData | undefined;
    await sendUpload(prepared, "X", async (_url, init) => {
      body = init.body as FormData;
      return new Response('{"path":"/p"}');
    });
    const response = new Response(body!);
    const text = await response.text();
    expect(text.indexOf('name="manifest"')).toBeLessThan(text.indexOf('name="f"'));
    expect(text).toContain("one");
    expect(text).not.toContain("no\r\n--");
  });

  test("the server's text is the error; 401 says the session is not signed in", async () => {
    const prepared = prepareInput([new File(["x"], "a.md")], "file");
    const fail = (status: number, body: string) => sendUpload(prepared, "Artifacts.PickFiles", async () => new Response(body, { status }));
    expect(await fail(413, '{"error":"upload too large (limit 200 MB)"}').catch((e: unknown) => e)).toMatchObject({
      name: "CallError",
      message: "upload too large (limit 200 MB)",
    });
    await expect(fail(401, '{"error":"not signed in"}')).rejects.toThrow("not signed in");
    await expect(fail(502, "<html>")).rejects.toThrow("ccweb answered 502");
    await expect(fail(200, "not json")).rejects.toThrow("not what was expected");
    await expect(fail(200, '{"path":""}')).rejects.toThrow("not what was expected");
    await expect(fail(200, '{"nope":1}')).rejects.toThrow("not what was expected");
    await expect(sendUpload(prepared, "X", () => Promise.reject(new Error("offline")))).rejects.toThrow("Could not reach ccweb: offline");
  });
});

// A fake <input type=file>.
function fakeInput() {
  const listeners: Record<string, () => void> = {};
  const state = { clicked: 0, removed: 0, attached: 0 };
  const input = {
    type: "",
    accept: "",
    webkitdirectory: false,
    hidden: false as boolean | string,
    files: null as ArrayLike<File> | null,
    addEventListener(type: string, listener: () => void) {
      listeners[type] = listener;
    },
    click() {
      state.clicked++;
    },
    remove() {
      state.removed++;
    },
  } satisfies Omit<InputLike, "addEventListener"> & { addEventListener(type: string, listener: () => void): void };
  return { input: input as InputLike, listeners, state };
}

describe("pickFiles", () => {
  const env = (fake: ReturnType<typeof fakeInput>, upload: (p: Prepared) => Promise<string>) => ({
    createInput: () => fake.input,
    attach: () => void fake.state.attached++,
    upload,
  });

  test("a file picker accepts the artifact kinds and is clicked before it returns", async () => {
    const fake = fakeInput();
    const pending = pickFiles("file", env(fake, async (p) => `/up/${p.manifest.root}`));
    expect(fake.state.clicked).toBe(1);
    expect(fake.state.attached).toBe(1);
    expect(fake.input.type).toBe("file");
    expect(fake.input.accept).toBe(".html,.htm,.md,.tsx,.jsx,.zip");
    expect(fake.input.webkitdirectory).toBe(false);
    expect(fake.input.hidden).toBe(true);
    fake.input.files = [new File(["# a"], "a.md")];
    fake.listeners.change!();
    expect(await pending).toEqual(["/up/a.md"]);
    expect(fake.state.removed).toBe(1);
  });

  test("a folder picker takes directories and uploads the folder", async () => {
    const fake = fakeInput();
    let sent: Prepared | undefined;
    const pending = pickFiles("folder", env(fake, async (p) => ((sent = p), "/up/site")));
    expect(fake.input.webkitdirectory).toBe(true);
    expect(fake.input.accept).toBe("");
    fake.input.files = [picked("site/index.html"), picked("site/node_modules/a.js")];
    fake.listeners.change!();
    expect(await pending).toEqual(["/up/site"]);
    expect(sent!.manifest.root).toBe("site");
    expect(sent!.manifest.dirs).toEqual(["node_modules"]);
  });

  test("cancel gives [] and uploads nothing; an empty file choice is a cancel too", async () => {
    const never = async () => {
      throw new Error("must not upload");
    };
    const a = fakeInput();
    const cancelled = pickFiles("file", env(a, never));
    a.listeners.cancel!();
    expect(await cancelled).toEqual([]);
    expect(a.state.removed).toBe(1);
    const b = fakeInput();
    const empty = pickFiles("file", env(b, never));
    b.input.files = [];
    b.listeners.change!();
    expect(await empty).toEqual([]);
  });

  test("an empty folder is not a cancel: it rejects with a short text", async () => {
    const never = async () => {
      throw new Error("must not upload");
    };
    const a = fakeInput();
    const empty = pickFiles("folder", env(a, never));
    a.input.files = [];
    a.listeners.change!();
    await expect(empty).rejects.toThrow(FOLDER_EMPTY);
    expect(a.state.removed).toBe(1);
  });

  test("a failed upload and a refused choice reject", async () => {
    const a = fakeInput();
    const failed = pickFiles("file", env(a, () => Promise.reject(new CallError("Artifacts.PickFiles", TOO_LARGE))));
    a.input.files = [new File(["x"], "a.md")];
    a.listeners.change!();
    await expect(failed).rejects.toThrow(TOO_LARGE);
    const b = fakeInput();
    const refused = pickFiles("folder", env(b, async () => "/x"));
    b.input.files = [new File(["x"], "loose.txt")];
    b.listeners.change!();
    await expect(refused).rejects.toThrow("The folder could not be read");
  });
});

function drop(init: { items?: { kind: string; entry: EntryLike | null }[]; files?: File[]; types?: string[] }): DropLike {
  return {
    clientX: 10,
    clientY: 20,
    dataTransfer: {
      types: init.types ?? ["Files"],
      items: init.items?.map((i) => ({ kind: i.kind, webkitGetAsEntry: () => i.entry })),
      files: init.files,
    },
  };
}

describe("drops", () => {
  function setup(upload: (p: Prepared) => Promise<string> = async (p) => `/up/${p.manifest.root}`) {
    const sent: Prepared[] = [];
    const drops = createDrops({ upload: async (p) => (sent.push(p), upload(p)) });
    const got: { paths: string[]; x: number; y: number }[] = [];
    const stop = drops.subscribe((d) => got.push(d));
    return { drops, got, sent, stop };
  }

  test("one dropped folder is uploaded and its path delivered, with the position", async () => {
    const { drops, got, sent } = setup();
    await drops.handle(drop({ items: [{ kind: "file", entry: dirEntry("site", [fileEntry("index.html")]) }] }));
    expect(got).toEqual([{ paths: ["/up/site"], x: 10, y: 20 }]);
    expect(sent).toHaveLength(1);
  });

  test("a dropped zip, and a browser without entries", async () => {
    const { drops, got } = setup();
    await drops.handle(drop({ items: [{ kind: "file", entry: fileEntry("pack.zip", "PK") }] }));
    await drops.handle(drop({ files: [new File(["# n"], "notes.md")] }));
    expect(got.map((d) => d.paths)).toEqual([["/up/pack.zip"], ["/up/notes.md"]]);
  });

  test("several items upload nothing: one placeholder each", async () => {
    const { drops, got, sent } = setup();
    await drops.handle(
      drop({
        items: [
          { kind: "file", entry: fileEntry("a.md") },
          { kind: "file", entry: fileEntry("b.md") },
          { kind: "file", entry: dirEntry("d", []) },
        ],
      }),
    );
    expect(got.map((d) => d.paths)).toEqual([["several:1", "several:2", "several:3"]]);
    expect(sent).toEqual([]);
    // Several without entries (files only) too.
    await drops.handle(drop({ files: [new File(["a"], "a"), new File(["b"], "b")] }));
    expect(got[1]!.paths).toEqual(["several:1", "several:2"]);
    expect(sent).toEqual([]);
  });

  test("other drags and empty drops are ignored", async () => {
    const { drops, got } = setup();
    await drops.handle(drop({ types: ["text/plain"], items: [{ kind: "string", entry: null }] }));
    await drops.handle(drop({ items: [] }));
    await drops.handle({ clientX: 0, clientY: 0, dataTransfer: null });
    expect(got).toEqual([]);
  });

  test("with no listener a drop uploads nothing and records no failure", async () => {
    const { drops, got, sent, stop } = setup();
    stop();
    await drops.handle(drop({ items: [{ kind: "file", entry: fileEntry("a.md") }] }));
    await drops.handle(drop({ files: [new File(["a"], "a"), new File(["b"], "b")] }));
    expect(sent).toEqual([]);
    expect(got).toEqual([]);
  });

  test("a failed upload delivers a placeholder, and the next Inspect or Create that names it fails with the reason", async () => {
    const { drops, got } = setup(() => Promise.reject(new CallError("Artifacts.PickFiles", TOO_LARGE)));
    await drops.handle(drop({ items: [{ kind: "file", entry: fileEntry("a.md") }] }));
    const [path] = got[0]!.paths;
    expect(path).toMatch(/^failed:\d+$/);
    expect(drops.failure("Artifacts.Inspect", [[path]])).toBe(TOO_LARGE);
    expect(drops.failure("Artifacts.Create", [{ paths: [path], title: "t" }])).toBe(TOO_LARGE);
    expect(drops.failure("Artifacts.Inspect", [["/up/other"]])).toBeNull();
    expect(drops.failure("Sessions.List", [[path]])).toBeNull();
    expect(drops.failure("Artifacts.Create", [null])).toBeNull();
    expect(drops.failure("Artifacts.Inspect", [])).toBeNull();
    // A preparation that fails (too many files) is reported the same way.
    const many = dirEntry("d", Array.from({ length: 2001 }, (_, i) => fileEntry(`f${i}`, "")), 500);
    await drops.handle(drop({ items: [{ kind: "file", entry: many }] }));
    expect(drops.failure("Artifacts.Inspect", [got[1]!.paths])).toBe(TOO_MANY_FILES);
  });

  test("unsubscribed listeners hear nothing; install listens to drop events", async () => {
    const { drops, got, stop } = setup();
    const target = new EventTarget();
    drops.install(target);
    const event = Object.assign(new Event("drop"), drop({ files: [new File(["x"], "a.md")] }));
    target.dispatchEvent(event);
    await new Promise((r) => setTimeout(r, 10));
    expect(got).toHaveLength(1);
    stop();
    target.dispatchEvent(Object.assign(new Event("drop"), drop({ files: [new File(["x"], "b.md")] })));
    await new Promise((r) => setTimeout(r, 10));
    expect(got).toHaveLength(1);
  });
});
