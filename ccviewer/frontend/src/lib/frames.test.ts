import { describe, expect, test } from "bun:test";
import { createHash } from "node:crypto";
import { artifactFrameURL, refusedLink } from "./frames.ts";

// The shape of a host of artifactfs.OriginKey.Host. Which 16 hex digits it holds
// does not matter here: the real ones come from a secret only the app has.
const host = (id: string) => "h" + createHash("sha256").update(id).digest("hex").slice(0, 16);

describe("artifactFrameURL", () => {
  test("returns the address of an artifact page as it is, in both forms", () => {
    for (const id of ["spike", "one", "a-b-9"]) {
      for (const url of [
        `artifact://${host(id)}/a/${id}/`,
        `http://${host(id)}.artifact.localhost/a/${id}/`,
        `artifact://${host(id)}/a/${id}/index.html?v=1#top`,
      ]) {
        expect(artifactFrameURL(url)).toBe(url);
      }
    }
  });

  test("refuses everything else", () => {
    const h = host("spike");
    for (const url of [
      "",
      "/a/spike/",
      "a/spike/",
      "about:blank",
      "about:srcdoc",
      "javascript:alert(1)",
      "data:text/html,<script>1</script>",
      `blob:mygo://localhost/1234`,
      `blob:artifact://${h}/a/spike/`,
      "file:///etc/hosts",
      "mygo://localhost/",
      "mygo://localhost/a/spike/",
      "https://example.com/a/spike/",
      `https://${h}.artifact.localhost/a/spike/`,
      `http://${h}.artifact.localhost.example.com/a/spike/`,
      `http://${h}.artifact.localhost:80/a/spike/`,
      `http://user@${h}.artifact.localhost/a/spike/`,
      `http://${h}/a/spike/`,
      `artifact://files/a/spike/`,
      `artifact://${h}.example.com/a/spike/`,
      `artifact://${h}@example.com/a/spike/`,
      `artifact://${h.slice(0, -1)}/a/spike/`,
      `artifact://${h}0/a/spike/`,
      `artifact://${h.toUpperCase()}/a/spike/`,
      `artifact://${h}`,
      `artifact://${h}/`,
      `artifact://${h}/b/spike/`,
      `artifact://${h}\\a\\spike\\`,
      `ARTIFACT://${h}/a/spike/`,
      ` artifact://${h}/a/spike/`,
      `\nartifact://${h}/a/spike/`,
      `x?u=artifact://${h}/a/spike/`,
    ]) {
      expect([url, artifactFrameURL(url)]).toEqual([url, null]);
    }
  });
});

// R13: which violations of the viewer's page show the "tried to open" bar.
describe("refusedLink", () => {
  const violation = (blockedURI: string, effectiveDirective = "frame-src", disposition = "enforce") => ({
    blockedURI,
    effectiveDirective,
    disposition,
  });

  test("offers the web address a frame was refused", () => {
    for (const [blockedURI, url, host] of [
      ["https://example.invalid/x?y=1#z", "https://example.invalid/x?y=1#z", "example.invalid"],
      ["http://example.invalid:8080/", "http://example.invalid:8080/", "example.invalid:8080"],
      // As a browser may report it: no more than the origin.
      ["https://example.invalid", "https://example.invalid/", "example.invalid"],
      ["HTTPS://EXAMPLE.invalid/A", "https://example.invalid/A", "example.invalid"],
      // What would read as one host and be another is written as it is.
      ["https://github.com@example.invalid/", "https://github.com@example.invalid/", "example.invalid"],
      ["https://bücher.example/‮", "https://xn--bcher-kva.example/%E2%80%AE", "xn--bcher-kva.example"],
    ]) {
      expect([blockedURI, refusedLink(violation(blockedURI!))]).toEqual([blockedURI, { url: url!, host: host! }]);
    }
  });

  test("shows nothing for any other address", () => {
    for (const blockedURI of [
      "",
      "inline",
      "eval",
      "self",
      "https",
      "http:",
      "https://",
      "https:///path",
      "https:example.invalid",
      "mailto:a@example.invalid",
      "mailto",
      "ftp://example.invalid/",
      "ws://example.invalid/",
      "wss://example.invalid/",
      "file:///etc/hosts",
      "file",
      "mygo://localhost/",
      "artifact://h0123456789abcdef/a/x/",
      "data:text/html,x",
      "data",
      "blob:https://example.invalid/1",
      "blob",
      "javascript:alert(1)",
      "//example.invalid/",
      " https://example.invalid/",
      "https://exa mple.invalid/",
    ]) {
      expect([blockedURI, refusedLink(violation(blockedURI))]).toEqual([blockedURI, null]);
    }
  });

  test("shows nothing for another directive, or a policy that only reports", () => {
    const url = "https://example.invalid/";
    for (const directive of ["img-src", "connect-src", "form-action", "default-src", "script-src", "frame-ancestors", "child-src", ""]) {
      expect([directive, refusedLink(violation(url, directive))]).toEqual([directive, null]);
    }
    expect(refusedLink(violation(url, "frame-src", "report"))).toBeNull();
  });
});
