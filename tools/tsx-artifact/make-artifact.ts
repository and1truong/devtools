// The TSX packaging tool (spec 10). Run it through ./make-artifact, which keeps
// Bun from taking settings from the folder it is run in
// (docs/plan/04-security.md section 5).

import { join, resolve } from "node:path";

import { help, parseArgs } from "./args";
import { printable, Refusal, UsageError } from "./errors";
import { decode, readInput } from "./input";
import { artifactFiles, checkOutput, readVendor, writeOutput } from "./output";
import { buildReport, checkReport, warningReport } from "./report";
import { chooseTitle } from "./titles";

export interface Environment {
  cwd: string;
  /** The folder of the built vendor bundle. */
  vendor: string;
  stdout: (text: string) => void;
  stderr: (text: string) => void;
}

export const vendorFolder = join(import.meta.dir, "../../ccviewer/internal/tsxvendor/dist");

/** Does what argv asks and returns the exit status. */
export async function main(argv: readonly string[], env: Environment): Promise<number> {
  try {
    const command = parseArgs(argv);
    if (command.type === "help") {
      env.stdout(help);
      return 0;
    }
    const input = await readInput(env.cwd, command.input);
    if (command.check) {
      env.stdout(checkReport(input.graph, input.skipped));
      return input.graph.problems.length ? 1 : 0;
    }

    const title = chooseTitle({ title: command.title, source: decode(input.files.get(input.entry)!), name: input.name });
    const name = input.mode === "folder" ? input.name : input.name.replace(/\.(tsx|jsx|ts)$/, "");
    const out = resolve(env.cwd, command.out ?? `${name}-artifact`);
    // Before the vendor bundle is read: a refused output is said first.
    checkOutput(input, out, command.zip);
    const files = artifactFiles(input, readVendor(env.vendor), title, command.tailwind);
    const written = writeOutput({ input, files, out, zip: command.zip });
    env.stderr(warningReport(input.graph));
    for (const warning of written.warnings) env.stderr(`WARNING ${printable(warning)}\n`);
    env.stdout(buildReport(out, title, files, input.skipped, written));
    return 0;
  } catch (error) {
    // 1 is what --check says about the sources; every failure is 2.
    const message = printable(error instanceof Error ? error.message : String(error));
    if (error instanceof UsageError) {
      env.stderr(`make-artifact: ${message}\nRun make-artifact --help for the usage.\n`);
    } else {
      env.stderr(`make-artifact: ${error instanceof Refusal ? "" : "failed: "}${message}\n`);
    }
    return 2;
  }
}

if (import.meta.main) {
  // Not process.exit, which may cut off what is still being written.
  process.exitCode = await main(process.argv.slice(2), {
    cwd: process.cwd(),
    vendor: vendorFolder,
    stdout: (text) => void process.stdout.write(text),
    stderr: (text) => void process.stderr.write(text),
  });
}
