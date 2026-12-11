import { afterAll, describe, expect, test } from "bun:test";
import { mkdtempSync, readdirSync, readFileSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { scan } from "../../ccviewer/frontend/scan.ts";
import { assertApplied, buildCcweb } from "./build.ts";

const roots: string[] = [];
afterAll(() => {
  for (const root of roots) rmSync(root, { recursive: true, force: true });
});

describe("the overrides are checked", () => {
  test("a build where one was not applied fails", () => {
    expect(() => assertApplied({ runtime: 0, frames: 1 })).toThrow("mygo-runtime override was not applied");
    expect(() => assertApplied({ runtime: 1, frames: 0 })).toThrow("frames override was not applied");
    expect(() => assertApplied({ runtime: 3, frames: 2 })).not.toThrow();
  });
});

describe("the bundle", () => {
  const outdir = mkdtempSync(join(tmpdir(), "ccweb-web-"));
  roots.push(outdir);
  let hits: Awaited<ReturnType<typeof buildCcweb>>;

  test("builds, with both overrides applied", async () => {
    hits = await buildCcweb(outdir);
    expect(hits.runtime).toBeGreaterThan(0);
    expect(hits.frames).toBeGreaterThan(0);
    expect(readdirSync(outdir).sort()).toEqual(["main.css", "main.js"]);
  }, 120_000);

  test("holds no MyGo runtime", () => {
    const code = readFileSync(join(outdir, "main.js"), "utf8");
    expect(code).not.toContain("webkit.messageHandlers");
    expect(code).not.toContain("window.mygo");
  });

  test("uses ccweb's frames and not ccviewer's", () => {
    const code = readFileSync(join(outdir, "main.js"), "utf8");
    expect(code).toContain("\\.localhost:");
    expect(code).not.toContain("artifact\\.localhost");
    expect(code).not.toContain("artifact://");
  });

  test("uses ccweb's runtime: the calls go to /rpc and the events to /events", () => {
    const code = readFileSync(join(outdir, "main.js"), "utf8");
    expect(code).toContain("/rpc/");
    expect(code).toContain("/events");
    expect(code).toContain("ccweb-events");
  });

  test("passes ccviewer's scan for code made out of strings", () => {
    expect(scan(outdir)).toEqual([]);
  });
});
