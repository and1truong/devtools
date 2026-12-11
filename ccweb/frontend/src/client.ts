// The bound methods that run in the browser (rpc-split.json "client"), not on
// the server. Each is called synchronously by bind: a tab opened after an await
// would be blocked by the browser.

import { CallError, type CallOptions } from "./rpc.ts";
import { checkRoute } from "./route.ts";
import { openTab } from "./tabs.ts";

export interface ClientDeps {
  openTab(path: string): void;
  writeText(text: string): Promise<void>;
}

export type ClientMethod = (args: unknown[], options?: CallOptions) => Promise<unknown>;
export type ClientTable = Record<string, ClientMethod>;

const ARTIFACT_ID = /^[a-z0-9-]+$/;

const realDeps: ClientDeps = {
  openTab,
  writeText: (text) => navigator.clipboard.writeText(text),
};

// A call that fails, or throws before it returns, rejects.
function guarded(method: string, run: () => Promise<unknown> | void): Promise<unknown> {
  try {
    return Promise.resolve(run());
  } catch (error) {
    return Promise.reject(error instanceof CallError ? error : new CallError(method, error instanceof Error ? error.message : String(error)));
  }
}

export function createClient(deps: ClientDeps = realDeps): ClientTable {
  return {
    "AppInfo.CopyText": ([text]) =>
      guarded("AppInfo.CopyText", () => {
        if (typeof text !== "string") throw new Error("invalid argument 0");
        return deps.writeText(text);
      }),

    "AppInfo.OpenWindow": ([route]) =>
      guarded("AppInfo.OpenWindow", () => {
        if (typeof route !== "string" || !checkRoute(route)) throw new Error("bad route");
        deps.openTab(route);
      }),

    // The server validates the id and the file and redirects (/open/artifact).
    "Artifacts.OpenWindow": ([id, rel]) =>
      guarded("Artifacts.OpenWindow", () => {
        if (typeof id !== "string" || !ARTIFACT_ID.test(id)) throw new Error("bad artifact id");
        const file = typeof rel === "string" && rel !== "" ? `?file=${encodeURIComponent(rel)}` : "";
        deps.openTab(`/open/artifact/${id}${file}`);
      }),

    // Until the upload (slice W6).
    "Artifacts.PickFiles": () => Promise.reject(new CallError("Artifacts.PickFiles", "Not available yet")),
  };
}
