// The two ways the tool says no, both with exit code 2 (spec 10 section 2).

/** The command line is wrong. */
export class UsageError extends Error {
  override name = "UsageError";
}

/** An input or an output is refused as unsafe or invalid. Nothing was written. */
export class Refusal extends Error {
  override name = "Refusal";
}

// What a terminal would obey: control characters, and the marks that reorder
// text. Names and messages come from files that may be anyone's.
const unprintable = /[\p{Cc}\u061c\u200e\u200f\u2028\u2029\u202a-\u202e\u2066-\u2069]/gu;

/** One line of text that is safe to print. */
export function printable(text: string): string {
  return text.replace(unprintable, "?");
}

/** The code of a file system error, "" for another one. */
export function errorCode(error: unknown): string {
  const code = (error as { code?: unknown } | null)?.code;
  return typeof code === "string" ? code : "";
}

/** A file system error in a few words. */
export function reason(error: unknown): string {
  return errorCode(error) || (error instanceof Error ? error.message : String(error));
}
