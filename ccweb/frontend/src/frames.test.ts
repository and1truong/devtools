import { describe, expect, test } from "bun:test";
import { artifactFrameURL, refusedLink } from "./frames.ts";

const host = "h0123456789abcdef";

describe("artifactFrameURL", () => {
  test("accepts a page of an artifact on the app's port", () => {
    for (const url of [`http://${host}.localhost:8123/a/spike/`, `http://${host}.localhost:8123/a/spike/index.html?x=1#y`]) {
      expect(artifactFrameURL(url, "8123")).toBe(url);
    }
  });

  test("refuses everything else", () => {
    for (const url of [
      `http://${host}.localhost:8124/a/x/`, // another port
      `http://${host}.localhost/a/x/`, // no port
      `http://${host}.localhost:81234/a/x/`,
      `http://${host}.localhost:8123/_vendor/x/`, // not a page
      `http://${host}.localhost:8123`, // no path
      `https://${host}.localhost:8123/a/x/`,
      `http://H${host.slice(1)}.localhost:8123/a/x/`,
      `http://h0123456789abcde.localhost:8123/a/x/`, // 15 hex
      `http://h0123456789abcdef0.localhost:8123/a/x/`, // 17 hex
      `http://${host}.localhost.:8123/a/x/`,
      `http://${host}.localhost:8123@evil.example/a/x/`,
      `http://evil.example/http://${host}.localhost:8123/a/x/`,
      `http://${host}.localhost:8123.evil.example/a/x/`,
      `http://${host}.artifact.localhost/a/x/`, // ccviewer's form
      `artifact://${host}/a/x/`,
      "http://127.0.0.1:8123/a/x/",
      "about:blank",
      "",
    ]) {
      expect([url, artifactFrameURL(url, "8123")]).toEqual([url, null]);
    }
  });

  test("a port that is not digits matches nothing", () => {
    for (const port of ["", "x", "80;", "8123|1", ".*", "123456"]) {
      expect([port, artifactFrameURL(`http://${host}.localhost:${port}/a/x/`, port)]).toEqual([port, null]);
    }
  });

  test("without a location there is no port to match", () => {
    expect(artifactFrameURL(`http://${host}.localhost:8123/a/x/`)).toBeNull();
  });
});

describe("refusedLink", () => {
  test("is ccviewer's: a refused web address of a frame-src", () => {
    expect(refusedLink({ effectiveDirective: "frame-src", blockedURI: "https://example.com/x", disposition: "enforce" })).toEqual({
      url: "https://example.com/x",
      host: "example.com",
    });
    expect(refusedLink({ effectiveDirective: "script-src", blockedURI: "https://example.com/x", disposition: "enforce" })).toBeNull();
  });
});
