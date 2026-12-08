import { describe, expect, test } from "bun:test";
import { anchorIds, artifactFile, decodeEntities, imageSource, linkTarget } from "./urls.ts";

const bases = [
  "artifact://h0123456789abcdef/a/doc/",
  "http://h0123456789abcdef.artifact.localhost/a/doc/",
];
const base = bases[0]!;

describe("links", () => {
  test("http, https and mailto", () => {
    expect(linkTarget("http://x.test/a")).toEqual({ kind: "web", href: "http://x.test/a" });
    expect(linkTarget("HTTPS://X.test")).toEqual({ kind: "web", href: "https://x.test/" });
    expect(linkTarget("https://x.test/?a=1&amp;b=2")).toEqual({ kind: "web", href: "https://x.test/?a=1&b=2" });
    expect(linkTarget("mailto:a@x.test?subject=hi")).toEqual({ kind: "web", href: "mailto:a@x.test?subject=hi" });
  });

  test("a place in the document", () => {
    expect(linkTarget("#part-2")).toEqual({ kind: "anchor", href: "#part-2" });
  });

  test("no other scheme or form", () => {
    for (const destination of [
      "",
      "   ",
      "javascript:alert(1)",
      "JavaScript:alert(1)",
      " javascript:alert(1)",
      "vbscript:x",
      "data:text/html,<script>1</script>",
      "data:image/png;base64,AAAA",
      "file:///etc/hosts",
      "ftp://x.test/",
      "blob:https://x.test/1",
      "about:blank",
      "mygo://localhost/",
      "artifact://h0123456789abcdef/a/other/",
      "tel:123",
      "http:x.test",
      "http:/x.test",
      "https://",
      "https://?x",
      "mailto:",
      "mailto://x.test",
      "//x.test/a",
      "/etc/hosts",
      "1:2",
      ":x",
    ]) {
      expect([destination, linkTarget(destination, base)]).toEqual([destination, null]);
    }
  });

  test("backslashes and control characters", () => {
    for (const destination of [
      "https:\\\\x.test",
      "https://x.test\\@y.test",
      "..\\up",
      "a\\)b",
      "&bsol;&bsol;x.test",
      "java\tscript:alert(1)",
      "java\nscript:alert(1)",
      "\u0001javascript:alert(1)",
      "java&#9;script:alert(1)",
      "java&Tab;script:alert(1)",
      "https://x.test/&#10;a",
      "a\u007fb",
    ]) {
      expect([destination, linkTarget(destination, base)]).toEqual([destination, null]);
    }
  });

  test("a scheme that is another once the references are read", () => {
    for (const destination of [
      "javascript&#58;alert(1)",
      "javascript&#x3A;alert(1)",
      "javascript&colon;alert(1)",
      "&#106;avascript:alert(1)",
      "&#32;javascript:alert(1)",
      // Allowed schemes, hidden: removed all the same.
      "https&#58;//x.test",
      "&#104;ttps://x.test",
      "http&colon;//x.test",
    ]) {
      expect([destination, linkTarget(destination, base)]).toEqual([destination, null]);
      expect([destination, imageSource(destination, base)]).toEqual([destination, null]);
    }
  });
});

describe("relative paths", () => {
  test("resolve below the artifact, in both forms of its origin", () => {
    for (const at of bases) {
      for (const [written, path] of [
        ["a.png", "a.png"],
        ["./a.png", "a.png"],
        ["img/a.png", "img/a.png"],
        ["img/../a.png", "a.png"],
        ["img/", "img/"],
        ["img/x/..", "img/"],
        ["./", ""],
        ["two words.md", "two%20words.md"],
        ["two%20words.md", "two%20words.md"],
        ["tiếng.png", "ti%E1%BA%BFng.png"],
        ["a%3Fb.png", "a%3Fb.png"],
        ["a.md#part", "a.md#part"],
        ["a.md?v=1&amp;w=2", "a.md?v=1&w=2"],
        ["?v=1", "?v=1"],
        ["javascript%3Aalert(1)", "javascript%3Aalert(1)"],
        ["x.test/..%2fa", "a"],
      ]) {
        expect(linkTarget(written!, at)).toEqual({ kind: "file", href: at + path });
        expect(imageSource(written!, at)).toBe(at + path);
      }
    }
  });

  test("never lead above it", () => {
    for (const written of [
      "..",
      "../",
      "../a",
      "../../etc/hosts",
      "a/../../b",
      "./../a",
      "%2e%2e/a",
      "%2E%2E/a",
      ".%2e/a",
      "..%2fa",
      "a%2f..%2f..%2fb",
      "%2e%2e%2f%2e%2e%2fccviewer.sqlite",
      "%2fetc%2fhosts/../../..",
      "..%5ca",
      "a%00",
      "a%0a",
      "bad%escape",
      "a\ud800b",
      "/a/doc/x",
      "&#47;etc",
      "&sol;&sol;x.test",
    ]) {
      expect([written, linkTarget(written, base)]).toEqual([written, null]);
      expect([written, imageSource(written, base)]).toEqual([written, null]);
    }
  });

  test("need a base that is a folder", () => {
    expect(linkTarget("a.md")).toBeNull();
    expect(imageSource("a.png")).toBeNull();
    expect(linkTarget("a.md", "artifact://h0123456789abcdef/a/doc")).toBeNull();
  });
});

describe("images", () => {
  test("http, https and data: of the image types", () => {
    expect(imageSource("https://x.test/a.png")).toBe("https://x.test/a.png");
    expect(imageSource("http://x.test/a.png")).toBe("http://x.test/a.png");
    for (const type of ["png", "gif", "jpeg", "webp", "svg+xml", "PNG"]) {
      expect(imageSource(`data:image/${type};base64,AAAA`)).toBe(`data:image/${type};base64,AAAA`);
    }
    expect(imageSource("data:image/svg+xml,%3Csvg/%3E")).toBe("data:image/svg+xml,%3Csvg/%3E");
  });

  test("nothing else", () => {
    for (const destination of [
      "data:text/html,<p>x</p>",
      "data:text/html;base64,AAAA",
      "data:image/bmp;base64,AAAA",
      "data:image/svg+xmlx,y",
      "data:image/png",
      "data:application/javascript,1",
      "data:,x",
      "mailto:a@x.test",
      "javascript:1",
      "file:///x.png",
      "blob:https://x.test/1",
      "#a",
      "//x.test/a.png",
    ]) {
      expect([destination, imageSource(destination, base)]).toEqual([destination, null]);
    }
  });
});

describe("the file a link names, for the artifact window", () => {
  test("is the path below the artifact, unescaped, without query and fragment", () => {
    for (const at of bases) {
      for (const [written, file] of [
        ["a.md", "a.md"],
        ["./sub/page.html?v=1#top", "sub/page.html"],
        ["sub/", "sub/"],
        ["sub/../a.md", "a.md"],
        ["a%20b%23c%3F.md", "a b#c?.md"],
        ["a%2520.md", "a%20.md"],
        ["báo%20cáo.md", "báo cáo.md"],
        ["a.md#x/../../y", "a.md"],
        ["./", ""],
        ["?v=1", ""],
      ]) {
        const target = linkTarget(written!, at);
        expect([written, target?.kind]).toEqual([written, "file"]);
        expect([written, artifactFile(target!.href, at)]).toEqual([written, file!]);
      }
    }
  });

  test("is nothing for an address not below the artifact", () => {
    for (const href of [
      "https://example.invalid/a.md",
      "artifact://h0123456789abcdef/a/other/a.md",
      "artifact://h0123456789abcdef/a/doc",
      "a.md",
      base + "%zz",
    ]) {
      expect([href, artifactFile(href, base)]).toEqual([href, null]);
    }
    expect(artifactFile(base + "a.md", base.slice(0, -1))).toBeNull();
  });
});

test("anchorIds", () => {
  expect(anchorIds("#my-part")).toEqual(["h-my-part"]);
  expect(anchorIds("#My-Part")).toEqual(["h-my-part", "h-My-Part"]);
  expect(anchorIds("#h-index")).toEqual(["h-h-index", "h-index"]);
  expect(anchorIds("#ti%E1%BA%BFng")).toEqual(["h-tiếng"]);
  expect(anchorIds("#100%")).toEqual(["h-100%"]);
  expect(anchorIds("#")).toEqual([]);
});

test("decodeEntities", () => {
  expect(decodeEntities("&amp;&lt;&gt;&quot;&apos;&#39;&#x27;&nope;& &#xD800;&#1114112;")).toBe(
    "&<>\"'''&nope;& ��",
  );
  expect(decodeEntities("&constructor;&__proto__;&toString;")).toBe("&constructor;&__proto__;&toString;");
});
