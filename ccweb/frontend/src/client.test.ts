import { describe, expect, test } from "bun:test";
import { createClient, type ClientDeps } from "./client.ts";
import { CallError } from "./rpc.ts";

function setup() {
  const opened: string[] = [];
  const copied: string[] = [];
  const deps: ClientDeps = {
    openTab: (path) => void opened.push(path),
    writeText: async (text) => void copied.push(text),
  };
  return { opened, copied, client: createClient(deps) };
}

describe("client methods", () => {
  test("AppInfo.OpenWindow opens a tab at a route, before it returns", () => {
    const { opened, client } = setup();
    const pending = client["AppInfo.OpenWindow"]!(["/s/x?week=all"]);
    expect(opened).toEqual(["/s/x?week=all"]); // nothing awaited first
    return expect(pending).resolves.toBeUndefined();
  });

  test("AppInfo.OpenWindow refuses a route that is not the app's", async () => {
    const { opened, client } = setup();
    for (const route of ["//example.com/", "https://example.com/", 5]) {
      const error = (await client["AppInfo.OpenWindow"]!([route]).catch((e: unknown) => e)) as CallError;
      expect(error).toBeInstanceOf(CallError);
      expect(error.message).toBe("bad route");
    }
    expect(opened).toEqual([]);
  });

  test("Artifacts.OpenWindow opens /open/artifact/<id>, with the file when given, before it returns", () => {
    const { opened, client } = setup();
    void client["Artifacts.OpenWindow"]!(["spike"]);
    expect(opened).toEqual(["/open/artifact/spike"]);
    void client["Artifacts.OpenWindow"]!(["spike", "docs/a b.html"]);
    expect(opened[1]).toBe("/open/artifact/spike?file=docs%2Fa%20b.html");
    void client["Artifacts.OpenWindow"]!(["spike", ""]);
    expect(opened[2]).toBe("/open/artifact/spike");
  });

  test("Artifacts.OpenWindow refuses an id that cannot be one", async () => {
    const { opened, client } = setup();
    for (const id of ["", "../x", "a/b", "A", "a?b", 1]) {
      const error = (await client["Artifacts.OpenWindow"]!([id]).catch((e: unknown) => e)) as CallError;
      expect(error).toBeInstanceOf(CallError);
    }
    expect(opened).toEqual([]);
  });

  test("AppInfo.CopyText writes the text", async () => {
    const { copied, client } = setup();
    await client["AppInfo.CopyText"]!(["/a/b"]);
    expect(copied).toEqual(["/a/b"]);
  });

  test("a failing clipboard rejects", async () => {
    const client = createClient({
      openTab: () => {},
      writeText: () => Promise.reject(new Error("denied")),
    });
    await expect(client["AppInfo.CopyText"]!(["x"])).rejects.toThrow("denied");
  });

  test("Artifacts.PickFiles is not available yet", async () => {
    const { client } = setup();
    await expect(client["Artifacts.PickFiles"]!(["file"])).rejects.toThrow("Not available yet");
  });
});
