// Accented text is written with escapes where its form matters, so that no
// editor can change it.

import { describe, expect, test } from "bun:test";
import { fold, tagKey } from "./fold.ts";

const nfd = (text: string) => text.normalize("NFD");
const nfc = (text: string) => text.normalize("NFC");

describe("fold", () => {
  test("lowercases and takes accents off", () => {
    expect(fold("Báo cáo TÀI chính")).toBe("bao cao tai chinh");
    expect(fold("Crème Brûlée, Ångström")).toBe("creme brulee, angstrom");
  });

  test("makes đ a d, in both cases", () => {
    expect(fold("Đổi tên đường")).toBe("doi ten duong");
  });

  test("gives one form whether composed or not", () => {
    for (const text of ["Báo cáo", "Đà Nẵng", "한글", "q̌"]) {
      expect(fold(nfd(text))).toBe(fold(nfc(text)));
    }
    // What is not an accent comes out composed.
    expect(fold(nfd("한글"))).toBe(nfc("한글"));
  });

  test("lets a text typed without accents find one with them", () => {
    expect(fold(nfd("Báo cáo quý")).includes(fold("bao cao"))).toBe(true);
    expect(fold("Bao cao").includes(fold("báo"))).toBe(true);
  });

  test("leaves the rest", () => {
    expect(fold("q3-report_2 (final).html")).toBe("q3-report_2 (final).html");
    expect(fold("")).toBe("");
  });
});

describe("tagKey", () => {
  test("is equal for the composed, decomposed and capital forms", () => {
    expect(tagKey(nfd("báo"))).toBe("báo");
    expect(tagKey(" BÁO ")).toBe("báo");
    expect(tagKey("Đổi")).toBe("đổi");
  });

  test("keeps accents apart", () => {
    expect(tagKey("báo")).not.toBe(tagKey("bao"));
    expect(tagKey("đa")).not.toBe(tagKey("da"));
  });
});
