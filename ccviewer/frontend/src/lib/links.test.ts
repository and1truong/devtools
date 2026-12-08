import { describe, expect, test } from "bun:test";
import { autolinkAt, linkMismatch, shownAddress } from "./links.ts";

describe("linkMismatch (R14)", () => {
  const evil = "https://evil.example/login";

  test.each([
    ["github.com", evil, "github.com"],
    ["GitHub.com", evil, "GitHub.com"],
    ["https://github.com/a/b", evil, "github.com"],
    ["http://github.com", evil, "github.com"],
    ["//github.com/x", evil, "github.com"],
    ["github.com/a/b", evil, "github.com"],
    ["www.paypal.com", evil, "www.paypal.com"],
    ["See github.com for more", evil, "github.com"],
    ["(github.com).", evil, "github.com"],
    ["**github.com**", evil, "github.com"],
    ["git​hub.com", evil, "github.com"], // a zero width space
    ["github。com", evil, "github。com"],
    ["аpple.com", "https://apple.com/", "аpple.com"], // a Cyrillic letter
    ["apple.com", "https://аpple.com/", "apple.com"],
    ["github.com", "https://github.com.evil.example/", "github.com"],
    ["github.com", "https://gist.github.com/x", "github.com"],
    ["github.com", "https://www.github.com/", "github.com"],
    ["127.0.0.1", evil, "127.0.0.1"],
    ["localhost:3000", evil, "localhost"],
    ["someone@bank.com", evil, "bank.com"],
    ["README.md", evil, "README.md"],
    ["paypal.com", "https://evil.example/paypal.com", "paypal.com"],
    ["github.com evil.example", evil, "github.com"],
    ["https://github.com@evil.example/", "https://github.com@evil.example/", "github.com"],
  ])("%p to %s says another host", (text, href, says) => {
    expect(linkMismatch(text, href)?.says).toBe(says);
  });

  test("names the host it opens, in the form that shows what it is", () => {
    expect(linkMismatch("github.com", evil)).toEqual({ says: "github.com", opens: "evil.example" });
    expect(linkMismatch("apple.com", "https://аpple.com/")?.opens).toMatch(/^xn--/);
    expect(linkMismatch("localhost:3000", "http://localhost:4000/")).toEqual({
      says: "localhost:3000",
      opens: "localhost:4000",
    });
  });

  test.each([
    ["the docs", evil],
    ["click here.", evil],
    ["github.com", "https://github.com/x"],
    ["GITHUB.COM.", "https://github.com/"],
    ["https://github.com/a?b=1#c", "https://github.com/other"],
    ["bücher.de", "https://xn--bcher-kva.de/"],
    ["localhost:3000", "http://localhost:3000/x"],
    ["example.com:443", "https://example.com/"],
    ["README.md", "https://github.com/o/r/blob/main/README.md"],
    ["run.sh", "https://example.com/scripts/run.sh"],
    ["main.go", "https://github.com/o/r"],
    ["index.ts", "https://github.com/o/r"],
    ["Node.js", "https://nodejs.org/"],
    ["React.memo", "https://react.dev/reference/react/memo"],
    ["config.yaml", evil],
    ["e.g. this", evil],
    ["version 1.2.3", evil],
    ["src/lib/links.ts", evil],
  ])("%p to %s says nothing else", (text, href) => {
    expect(linkMismatch(text, href)).toBeNull();
  });

  test("a mail link is judged by the domains it writes to", () => {
    expect(linkMismatch("help@bank.com", "mailto:help@bank.com")).toBeNull();
    expect(linkMismatch("bank.com", "mailto:help@bank.com?subject=x")).toBeNull();
    expect(linkMismatch("write to us", "mailto:x@evil.example")).toBeNull();
    expect(linkMismatch("help@bank.com", "mailto:x@evil.example")).toEqual({ says: "bank.com", opens: "evil.example" });
    expect(linkMismatch("help@bank.com", "mailto:help@bank.com?bcc=x%40evil.example")?.opens).toBe("evil.example");
  });

  test("an address it cannot read says nothing", () => {
    expect(linkMismatch("github.com", "not an address")).toBeNull();
    expect(linkMismatch("github.com", "file:///etc/hosts")).toBeNull();
  });

  test("a long text is read in time", () => {
    const text = "a.".repeat(100_000) + " " + "x ".repeat(100_000);
    expect(linkMismatch(text, evil)).toBeNull();
  });
});

describe("autolinkAt", () => {
  const first = (text: string) => autolinkAt(text, text.toLowerCase().indexOf("http"));

  test.each([
    ["see http://x.test/a_b_c?d=1&e=2#f now", "http://x.test/a_b_c?d=1&e=2#f"],
    ["HTTPS://X.test/Y", "HTTPS://X.test/Y"],
    ["at https://x.test.", "https://x.test"],
    ["really https://x.test/a?!", "https://x.test/a"],
    ["**https://x.test**", "https://x.test"],
    ["(https://x.test/a)", "https://x.test/a"],
    ["https://x.test/a_(b) c", "https://x.test/a_(b)"],
    ["[https://x.test](https://y.test)", "https://x.test"],
    ["<https://x.test>", "https://x.test"],
    ['"https://x.test"', "https://x.test"],
    ["xem https://x.test。Rồi", "https://x.test"],
    ["https://x.test\\n", "https://x.test"],
    ["https://x.test/(", "https://x.test/"],
  ])("%p", (text, url) => {
    expect(first(text)).toBe(url);
  });

  test("not in a word, and not without a host", () => {
    expect(first("xhttps://x.test")).toBeNull();
    expect(first("đhttp://x.test")).toBeNull();
    expect(first("http:// and no more")).toBeNull();
    expect(first("https://...")).toBeNull();
    expect(autolinkAt("ftp://x.test", 0)).toBeNull();
  });
});

test("shownAddress keeps the host in sight (R14)", () => {
  expect(shownAddress("https://x.test/a@b?c=d")).toBe("https://x.test/a@b?c=d");
  expect(shownAddress("https://me@x.test/")).toBe("https://me@x.test/");
  expect(shownAddress(`https://github.com.${"a".repeat(500)}@evil.example/x`)).toBe("https://…@evil.example/x");
  expect(shownAddress(`https://${"a".repeat(40)}@b@evil.example/`)).toBe("https://…@evil.example/");
  expect(shownAddress("mailto:someone@x.test")).toBe("mailto:someone@x.test");
});
