// The zip of an output folder (spec 10 section 4.3): no zip64, no encryption,
// no folder entries. Its comment says that this tool wrote it and what it wrote,
// so that a later run replaces no other file.

import { createHash } from "node:crypto";
import { crc32, deflateRawSync } from "node:zlib";

import { Refusal } from "./errors";
import { checkDuplicates, checkPath } from "./paths";

export interface Entry {
  name: string;
  data: Uint8Array;
}

export interface ZipLimits {
  entries: number;
  /** Of the whole file, so that every size and offset in it is smaller still. */
  bytes: number;
}

// Without zip64 a size or an offset has 32 bits, and 0xFFFFFFFF means "look
// elsewhere".
export const zipLimits: ZipLimits = { entries: 65535, bytes: 0xfffffffe };

const utf8Name = 0x0800;
const versionNeeded = 20;
const madeByUnix = (3 << 8) | versionNeeded;
// A regular file, -rw-r--r--, in the upper half of the external attributes.
const unixMode = (0o100644 << 16) >>> 0;
// 1980-01-01, the first day a zip can say: one input gives one zip.
const dosDate = (1 << 5) | 1;

const commentPrefix = "tsx-artifact sha256=";
const commentLength = commentPrefix.length + 64;
const endLength = 22;

const sha256 = (data: Uint8Array) => createHash("sha256").update(data).digest("hex");

export function buildZip(entries: readonly Entry[], limit: ZipLimits = zipLimits): Uint8Array {
  if (entries.length > limit.entries) throw new Refusal(`more than ${limit.entries} files for a zip`);
  for (const { name } of entries) checkPath(name);
  checkDuplicates(entries.map((e) => e.name));

  const parts: Uint8Array[] = [];
  const directory: Uint8Array[] = [];
  let offset = 0;
  const tooLarge = () => new Refusal(`the zip would be larger than ${limit.bytes} bytes`);
  for (const { name, data } of entries) {
    if (data.length > limit.bytes) throw tooLarge();
    const deflated = deflateRawSync(data, { level: 9 });
    const stored = deflated.length >= data.length;
    const body = stored ? data : deflated;
    const nameBytes = Buffer.from(name, "utf8");

    // What the local header and the directory record both say, from "version
    // needed" to the length of the extra field.
    const common = Buffer.alloc(26);
    common.writeUInt16LE(versionNeeded, 0);
    common.writeUInt16LE(utf8Name, 2);
    common.writeUInt16LE(stored ? 0 : 8, 4);
    common.writeUInt16LE(0, 6); // time
    common.writeUInt16LE(dosDate, 8);
    common.writeUInt32LE(crc32(data) >>> 0, 10);
    common.writeUInt32LE(body.length, 14);
    common.writeUInt32LE(data.length, 18);
    common.writeUInt16LE(nameBytes.length, 22);

    const local = Buffer.alloc(4);
    local.writeUInt32LE(0x04034b50, 0);
    parts.push(local, common, nameBytes, body);

    const head = Buffer.alloc(6);
    head.writeUInt32LE(0x02014b50, 0);
    head.writeUInt16LE(madeByUnix, 4);
    // No comment, disk 0, no internal attributes.
    const tail = Buffer.alloc(14);
    tail.writeUInt32LE(unixMode, 6);
    tail.writeUInt32LE(offset, 10);
    directory.push(head, common, tail, nameBytes);

    offset += local.length + common.length + nameBytes.length + body.length;
    if (offset > limit.bytes) throw tooLarge();
  }
  const directorySize = directory.reduce((sum, part) => sum + part.length, 0);
  if (offset + directorySize + endLength + commentLength > limit.bytes) throw tooLarge();

  const content = Buffer.concat([...parts, ...directory]);
  const end = Buffer.alloc(endLength);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(entries.length, 8);
  end.writeUInt16LE(entries.length, 10);
  end.writeUInt32LE(directorySize, 12);
  end.writeUInt32LE(offset, 16);
  end.writeUInt16LE(commentLength, 20);
  return Buffer.concat([content, end, Buffer.from(commentPrefix + sha256(content), "ascii")]);
}

/** Whether data is, unchanged, a zip that buildZip made. */
export function isOwnZip(data: Uint8Array): boolean {
  const at = data.length - endLength - commentLength;
  if (at < 0) return false;
  const buffer = Buffer.from(data.buffer, data.byteOffset, data.byteLength);
  if (buffer.readUInt32LE(at) !== 0x06054b50 || buffer.readUInt16LE(at + 20) !== commentLength) return false;
  return buffer.toString("latin1", at + endLength) === commentPrefix + sha256(buffer.subarray(0, at));
}
