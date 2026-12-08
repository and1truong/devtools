import { describe, expect, test } from "bun:test";
import { randomBytes } from "node:crypto";
import { crc32 } from "node:zlib";

import { readZip } from "./testing";
import { buildZip, isOwnZip, zipLimits } from "./zip";

const text = (s: string) => new TextEncoder().encode(s);

const entries = [
  { name: "index.html", data: text("<p>".repeat(500)) },
  { name: "lib/báo cáo.ts", data: text("x") },
  { name: "random.bin", data: new Uint8Array(randomBytes(4096)) },
  { name: "empty", data: new Uint8Array() },
];

describe("a zip", () => {
  const read = readZip(buildZip(entries));

  test("holds the files in their order, with no folder entries", () => {
    expect(read.map((e) => e.name)).toEqual(entries.map((e) => e.name));
    read.forEach((e, i) => expect(e.data.equals(Buffer.from(entries[i]!.data))).toBe(true));
  });

  test("deflates, or stores what deflate does not make smaller", () => {
    expect(read.map((e) => e.method)).toEqual([8, 0, 0, 0]);
  });

  test("marks every entry as a Unix file 0100644 with a UTF-8 name", () => {
    for (const [i, e] of read.entries()) {
      expect(e.mode).toBe(0o100644);
      expect(e.madeBy >> 8).toBe(3);
      expect(e.flags).toBe(0x0800); // no encryption, no data descriptor
      expect(e.crc).toBe(crc32(entries[i]!.data) >>> 0);
    }
  });

  test("is the same for the same files", () => {
    expect(Buffer.from(buildZip(entries)).equals(Buffer.from(buildZip(entries)))).toBe(true);
  });
});

describe("refuses", () => {
  const one = (name: string) => ({ name, data: text("x") });

  test.each(["", "/a", "a/", "../a", "a\\b", "__MACOSX/a"])("the name %j", (name) => {
    expect(() => buildZip([one(name)])).toThrow("unsafe path");
  });

  test("names that differ in case only", () => {
    expect(() => buildZip([one("a.ts"), one("A.TS")])).toThrow("duplicate path");
  });

  test("more than 65,535 entries", () => {
    expect(zipLimits.entries).toBe(65535);
    const many = Array.from({ length: 65536 }, (_, i) => one(`f${i}`));
    expect(() => buildZip(many)).toThrow("more than 65535 files");
  });

  test("more than 4 GiB, of one file or of all", () => {
    expect(zipLimits.bytes).toBe(2 ** 32 - 2);
    const data = new Uint8Array(randomBytes(600));
    expect(() => buildZip([{ name: "a", data }], { ...zipLimits, bytes: 500 })).toThrow("larger than 500 bytes");
    expect(() => buildZip([one("a"), one("b")], { ...zipLimits, bytes: 80 })).toThrow("larger than 80 bytes");
    // The central directory and the end count too.
    const size = buildZip([one("a")]).length;
    expect(() => buildZip([one("a")], { ...zipLimits, bytes: size })).not.toThrow();
    expect(() => buildZip([one("a")], { ...zipLimits, bytes: size - 1 })).toThrow("larger than");
  });
});

describe("which zip is the tool's", () => {
  const zip = buildZip(entries);

  test("one it made", () => {
    expect(isOwnZip(zip)).toBe(true);
    expect(isOwnZip(buildZip([]))).toBe(true);
  });

  test("not one changed, cut, extended or made by another", () => {
    const changed = Uint8Array.from(zip);
    changed[40]! ^= 1;
    expect(isOwnZip(changed)).toBe(false);
    expect(isOwnZip(zip.subarray(0, zip.length - 1))).toBe(false);
    expect(isOwnZip(Buffer.concat([zip, text("x")]))).toBe(false);
    // An empty zip without a comment.
    const bare = new Uint8Array(22);
    bare.set([0x50, 0x4b, 5, 6]);
    expect(isOwnZip(bare)).toBe(false);
    expect(isOwnZip(text("not a zip"))).toBe(false);
    expect(isOwnZip(new Uint8Array())).toBe(false);
  });
});
