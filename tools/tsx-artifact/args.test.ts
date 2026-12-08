import { describe, expect, test } from "bun:test";

import { parseArgs } from "./args";
import { UsageError } from "./errors";

const base = { type: "run", input: "in", out: undefined, zip: false, title: undefined, tailwind: true, check: false } as const;

describe("accepted", () => {
  test.each([
    [["in"], base],
    [["in", "--out", "dist"], { ...base, out: "dist" }],
    [["--out=dist", "in"], { ...base, out: "dist" }],
    [["in", "-o", "dist"], { ...base, out: "dist" }],
    [["in", "-o=dist"], { ...base, out: "dist" }],
    [["in", "--zip", "--no-tailwind"], { ...base, zip: true, tailwind: false }],
    [["in", "--title", "My page"], { ...base, title: "My page" }],
    [["in", "--title=a=b"], { ...base, title: "a=b" }],
    [["in", "--title=-draft-"], { ...base, title: "-draft-" }],
    [["in", "--out=--odd"], { ...base, out: "--odd" }],
    [["in", "--check", "--title", "T", "--no-tailwind"], { ...base, check: true, title: "T", tailwind: false }],
  ])("%j", (argv, want) => {
    expect(parseArgs(argv as string[])).toEqual(want);
  });

  test.each([[["--help"]], [["-h"]], [["in", "--check", "--zip", "-h"]]])("help: %j", (argv) => {
    expect(parseArgs(argv)).toEqual({ type: "help" });
  });
});

describe("usage errors", () => {
  test.each([
    [[], "missing input"],
    [["--zip"], "missing input"],
    [[""], "missing input"],
    [["a", "b"], "one input only"],
    [["in", "--nope"], "unknown option --nope"],
    [["in", "-x=1"], "unknown option -x"],
    [["in", "--out"], "--out needs a value"],
    [["in", "--out", "--zip"], "--out needs a value"],
    [["in", "--out="], "--out needs a value"],
    [["in", "-o", ""], "-o needs a value"],
    [["in", "--title"], "--title needs a value"],
    [["in", "--title", ""], "--title is empty"],
    [["in", "--title="], "--title is empty"],
    // Empty after cleaning.
    [["in", "--title", " \t\u0007 "], "--title is empty"],
    [["in", "--zip=yes"], "--zip takes no value"],
    [["in", "--check", "--out", "x"], "--check writes nothing"],
    [["in", "--check", "--zip"], "--check writes nothing"],
    [["in", "--check", "-o=x"], "--check writes nothing"],
  ])("%j", (argv, message) => {
    expect(() => parseArgs(argv as string[])).toThrow(UsageError);
    expect(() => parseArgs(argv as string[])).toThrow(message as string);
  });
});
