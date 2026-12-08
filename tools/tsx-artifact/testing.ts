// What the tests of the tool share. Everything is written in temporary folders.

import { createHash } from "node:crypto";
import { lstatSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, readlinkSync, realpathSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { inflateRawSync } from "node:zlib";

import { main } from "./make-artifact.ts";

const folders: string[] = [];

/** A new empty folder, removed by removeFolders. */
export function folder(): string {
  const made = realpathSync(mkdtempSync(join(tmpdir(), "tsx-artifact-test-")));
  folders.push(made);
  return made;
}

export function removeFolders(): void {
  for (const made of folders.splice(0)) rmSync(made, { recursive: true, force: true });
}

/** Writes files by path under root, and returns root. */
export function put(root: string, files: Record<string, string | Uint8Array>): string {
  for (const [path, content] of Object.entries(files)) {
    mkdirSync(dirname(join(root, path)), { recursive: true });
    writeFileSync(join(root, path), content);
  }
  return root;
}

/** Everything under root: the content of a file, the target of a link, "/" for a folder. */
export function tree(root: string): Record<string, string> {
  const found: Record<string, string> = {};
  const visit = (inside: string) => {
    for (const name of readdirSync(join(root, inside)).sort()) {
      const path = inside ? `${inside}/${name}` : name;
      const stat = lstatSync(join(root, path));
      if (stat.isSymbolicLink()) found[path] = `-> ${readlinkSync(join(root, path))}`;
      else if (stat.isDirectory()) {
        found[path] = "/";
        visit(path);
      } else if (stat.isFile()) found[path] = readFileSync(join(root, path), "utf8");
      else found[path] = "special";
    }
  };
  visit("");
  return found;
}

/** A vendor bundle of small invented files, with the real wrapper page. */
export function fakeVendor(): string {
  const root = folder();
  const contents: Record<string, string> = {
    "react.js": "export const fake = 'react';\n",
    "runtime.js": "// fake runtime\n",
    "wrapper.html": readFileSync(join(import.meta.dir, "../../ccviewer/tsxvendor/wrapper.html"), "utf8"),
  };
  const files = Object.entries(contents).map(([file, content]) => ({
    file,
    size: Buffer.byteLength(content),
    sha256: createHash("sha256").update(content).digest("hex"),
  }));
  return put(root, { ...contents, "manifest.json": JSON.stringify({ hash: "0", files }), "README.md": "not copied\n" });
}

/** Runs the tool in this process. */
export async function run(cwd: string, argv: string[], vendor = fakeVendor()) {
  let stdout = "";
  let stderr = "";
  const code = await main(argv, {
    cwd,
    vendor,
    stdout: (text) => void (stdout += text),
    stderr: (text) => void (stderr += text),
  });
  return { code, stdout, stderr };
}

export interface ZipEntry {
  name: string;
  data: Buffer;
  method: number;
  flags: number;
  madeBy: number;
  mode: number;
  crc: number;
}

/** A reader of the zips the tool writes, from their central directory. */
export function readZip(zip: Uint8Array): ZipEntry[] {
  const b = Buffer.from(zip);
  let end = b.length - 22;
  while (end >= 0 && b.readUInt32LE(end) !== 0x06054b50) end--;
  const count = b.readUInt16LE(end + 10);
  let at = b.readUInt32LE(end + 16);
  const entries: ZipEntry[] = [];
  for (let i = 0; i < count; i++) {
    if (b.readUInt32LE(at) !== 0x02014b50) throw new Error("bad directory record");
    const nameLength = b.readUInt16LE(at + 28);
    const name = b.toString("utf8", at + 46, at + 46 + nameLength);
    const method = b.readUInt16LE(at + 10);
    const compressed = b.readUInt32LE(at + 20);
    const local = b.readUInt32LE(at + 42);
    if (b.readUInt32LE(local) !== 0x04034b50) throw new Error("bad local header");
    // The local header says the same as the record.
    if (!b.subarray(local + 4, local + 30).equals(b.subarray(at + 6, at + 32))) throw new Error("headers differ");
    const start = local + 30 + b.readUInt16LE(local + 26) + b.readUInt16LE(local + 28);
    const body = b.subarray(start, start + compressed);
    const data = method === 8 ? inflateRawSync(body) : Buffer.from(body);
    if (data.length !== b.readUInt32LE(at + 24)) throw new Error("bad size");
    entries.push({
      name,
      data,
      method,
      flags: b.readUInt16LE(at + 8),
      madeBy: b.readUInt16LE(at + 4),
      mode: b.readUInt32LE(at + 38) >>> 16,
      crc: b.readUInt32LE(at + 16),
    });
    at += 46 + nameLength + b.readUInt16LE(at + 30) + b.readUInt16LE(at + 32);
  }
  return entries;
}
