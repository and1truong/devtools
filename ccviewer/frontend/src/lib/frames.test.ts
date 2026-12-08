import { describe, expect, test } from "bun:test";
import { createHash } from "node:crypto";
import { artifactFrameURL } from "./frames.ts";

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
