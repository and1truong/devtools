// A call of a bound Go method: POST /rpc/<Service>/<Method> with the JSON array
// the generated client's mapper returns (docs/ccweb/01-architecture.md section 5).

/** What the page shows for a request without the cookie (internal/server/pages.go). */
export const NOT_SIGNED_IN = "This ccweb session is not signed in. Run `ccweb open` in a terminal.";

/** The error of a call that failed, in the shape of mygo-runtime's CallError. */
export class CallError extends Error {
  override readonly name = "CallError";
  readonly method: string;

  constructor(method: string, message: string) {
    super(message);
    this.method = method;
  }
}

export interface CallOptions {
  signal?: AbortSignal;
}

export type FetchFn = (input: string, init: RequestInit) => Promise<Response>;

// The text of an error reply: {"error": "..."}, else what the status says.
export async function failureText(res: Response): Promise<string> {
  if (res.status === 401) return NOT_SIGNED_IN;
  try {
    const body: unknown = JSON.parse(await res.text());
    if (typeof body === "object" && body !== null && "error" in body && typeof body.error === "string") {
      return body.error;
    }
  } catch {
    // not JSON: the status below
  }
  return `ccweb answered ${res.status}`;
}

/**
 * Calls the method on the server. An abort of options.signal cancels the fetch
 * (the server cancels the method's context) and rejects with the signal's
 * reason, as mygo-runtime does. Any other failure is a CallError whose message
 * is the server's text.
 */
export async function rpcCall<T = unknown>(
  method: string,
  args: unknown[],
  options: CallOptions = {},
  doFetch: FetchFn = (input, init) => fetch(input, init),
): Promise<T> {
  const [service, name] = method.split(".");
  if (!service || !name) throw new CallError(method, "unknown method");
  let res: Response;
  try {
    res = await doFetch(`/rpc/${encodeURIComponent(service)}/${encodeURIComponent(name)}`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(args),
      credentials: "same-origin",
      cache: "no-store",
      signal: options.signal,
    });
  } catch (error) {
    if (options.signal?.aborted) throw options.signal.reason;
    throw new CallError(method, `Could not reach ccweb: ${error instanceof Error ? error.message : String(error)}`);
  }
  if (!res.ok) throw new CallError(method, await failureText(res));
  let text: string;
  try {
    text = await res.text();
  } catch (error) {
    if (options.signal?.aborted) throw options.signal.reason;
    throw new CallError(method, "The reply of ccweb was cut off");
  }
  if (text === "") return undefined as T;
  try {
    return JSON.parse(text) as T;
  } catch {
    throw new CallError(method, "The reply of ccweb is not JSON");
  }
}
