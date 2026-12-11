import { describe, expect, test } from "bun:test";
import { CallError, NOT_SIGNED_IN, rpcCall, type FetchFn } from "./rpc.ts";

function reply(status: number, body: string): FetchFn {
  return async () => new Response(body, { status });
}

describe("rpcCall", () => {
  test("posts the argument array as JSON to /rpc/Service/Method with the cookie", async () => {
    let seen: { url: string; init: RequestInit } | undefined;
    const doFetch: FetchFn = async (url, init) => {
      seen = { url, init };
      return new Response('{"a":1}');
    };
    const result = await rpcCall("Sessions.Entries", ["f.jsonl", 0, 50], {}, doFetch);
    expect(result).toEqual({ a: 1 });
    expect(seen?.url).toBe("/rpc/Sessions/Entries");
    expect(seen?.init.method).toBe("POST");
    expect(seen?.init.body).toBe('["f.jsonl",0,50]');
    expect(new Headers(seen?.init.headers).get("Content-Type")).toBe("application/json");
    expect(seen?.init.credentials).toBe("same-origin");
  });

  test("a method without a result gives null or undefined", async () => {
    expect(await rpcCall("AppInfo.OpenExternal", ["x"], {}, reply(200, "null"))).toBeNull();
    expect(await rpcCall("AppInfo.OpenExternal", ["x"], {}, reply(200, ""))).toBeUndefined();
  });

  test("an error reply is a CallError with the server's text", async () => {
    const error = await rpcCall("Tags.Rename", ["a", "b"], {}, reply(422, '{"error":"tag exists"}')).catch((e: unknown) => e);
    expect(error).toBeInstanceOf(Error);
    expect(error).toBeInstanceOf(CallError);
    const call = error as CallError;
    expect(call.name).toBe("CallError");
    expect(call.method).toBe("Tags.Rename");
    expect(call.message).toBe("tag exists");
  });

  test("a 401 shows the sign-in text, whatever the body says", async () => {
    for (const body of ['{"error":"not signed in"}', "<html>", ""]) {
      const error = (await rpcCall("Sessions.List", [], {}, reply(401, body)).catch((e: unknown) => e)) as CallError;
      expect(error.message).toBe(NOT_SIGNED_IN);
      expect(error.message).toContain("ccweb open");
    }
  });

  test("a reply that is not the error JSON is named by its status", async () => {
    const error = (await rpcCall("Sessions.List", [], {}, reply(502, "bad gateway")).catch((e: unknown) => e)) as CallError;
    expect(error.message).toBe("ccweb answered 502");
  });

  test("an abort cancels the fetch and rejects with the signal's reason", async () => {
    const controller = new AbortController();
    let signal: AbortSignal | null | undefined;
    const doFetch: FetchFn = (_url, init) =>
      new Promise((_resolve, reject) => {
        signal = init.signal;
        init.signal?.addEventListener("abort", () => reject(init.signal?.reason));
      });
    const pending = rpcCall("Insights.Create", ["f"], { signal: controller.signal }, doFetch).catch((e: unknown) => e);
    controller.abort(new Error("stopped"));
    expect(signal).toBe(controller.signal);
    expect(((await pending) as Error).message).toBe("stopped");
  });

  test("a network failure is a CallError", async () => {
    const doFetch: FetchFn = async () => {
      throw new TypeError("Failed to fetch");
    };
    const error = (await rpcCall("Sessions.List", [], {}, doFetch).catch((e: unknown) => e)) as CallError;
    expect(error).toBeInstanceOf(CallError);
    expect(error.message).toContain("Failed to fetch");
  });

  test("a reply that is not JSON is a CallError", async () => {
    const error = (await rpcCall("Sessions.List", [], {}, reply(200, "<html>")).catch((e: unknown) => e)) as CallError;
    expect(error).toBeInstanceOf(CallError);
  });
});
