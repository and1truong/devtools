// What app/Markdown.tsx makes of hostile text (docs/plan/04-security.md R7).
// The page is rendered as React would, and everything in it must be on the
// lists below: elements, attributes and addresses.

import { describe, expect, test } from "bun:test";
import { createElement } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { Markdown } from "../../app/Markdown.tsx";
import { decodeEntities } from "./urls.ts";

const base = "artifact://h0123456789abcdef/a/doc/";

const render = (source: string, at?: string) => renderToStaticMarkup(createElement(Markdown, { source, base: at }));

const elements = new Set(
  "div h1 h2 h3 h4 h5 h6 p pre code blockquote ul ol li input table thead tbody tr th td hr br strong em del a span img".split(" "),
);
const attributes = new Set(
  "class id data-lang start type checked disabled readonly style href data-link title rel src alt loading referrerpolicy".split(" "),
);

// Everything about the page that is not on the lists. React escapes "<", ">"
// and '"' in text and values, so every "<" starts a tag of its own making.
function violations(html: string): string[] {
  const found: string[] = [];
  for (const [tag, name, rest] of html.matchAll(/<\/?([^\s/>]*)([^>]*)>/g)) {
    if (!elements.has(name!)) found.push(`element ${tag}`);
    const left = rest!.replace(/\s+([^\s=/>]+)(?:="([^"]*)")?/g, (_, attribute: string, written = "") => {
      const key = attribute.toLowerCase();
      const value = decodeEntities(written as string);
      if (!attributes.has(key)) found.push(`attribute ${attribute} of ${name}`);
      if (key === "href" && !/^(https?:\/\/|mailto:|#|artifact:\/\/h0123456789abcdef\/a\/doc\/)/.test(value)) {
        found.push(`href ${value}`);
      }
      // No image of the web: the app's page does not load one (R14).
      const image = /^(data:image\/(png|gif|jpeg|webp|svg\+xml)[;,]|artifact:\/\/h0123456789abcdef\/a\/doc\/)/i;
      if (key === "src" && !image.test(value)) found.push(`src ${value}`);
      if (key === "style" && !/^text-align:(left|center|right)$/.test(value)) found.push(`style ${value}`);
      if (key === "type" && value !== "checkbox") found.push(`input ${value}`);
      return "";
    });
    if (left.replace(/[\s/]/g, "") !== "") found.push(`unread ${tag}`);
  }
  return found;
}

const payloads = [
  "<script>alert(1)</script>",
  "<img src=x onerror=alert(1)>",
  "<svg/onload=alert(1)>",
  '<iframe src="javascript:alert(1)"></iframe>',
  '<a href="javascript:alert(1)">x</a>',
  '<div onclick="alert(1)">x</div>',
  '<object data="data:text/html,x"></object>',
  "<style>body{display:none}</style>",
  '<meta http-equiv="refresh" content="0;url=https://x.test">',
  "<!--><img src=x onerror=alert(1)>-->",
  "[a](javascript:alert(1))",
  "[a](JaVaScRiPt:alert(1))",
  "[a]( javascript:alert(1) )",
  "[a](<javascript:alert(1)>)",
  "[a](javascript&#58;alert(1))",
  "[a](javascript&#x3a;alert(1))",
  "[a](javascript&colon;alert(1))",
  "[a](&#x6A;avascript:alert(1))",
  "[a](java&#x09;script:alert(1))",
  "[a](java\tscript:alert(1))",
  "[a](\u0001javascript:alert(1))",
  "[a](javascript\\:alert(1))",
  "[a](vbscript:msgbox(1))",
  "[a](data:text/html,<script>alert(1)</script>)",
  "[a](data:text/html;base64,PHNjcmlwdD5hbGVydCgxKTwvc2NyaXB0Pg==)",
  "[a](file:///etc/passwd)",
  "[a](mygo://localhost/x)",
  "![a](javascript:alert(1))",
  "![a](data:text/html,<script>alert(1)</script>)",
  '![a" onerror="alert(1)](https://x.test/a.png)',
  '![a](https://x.test/a.png" onerror="alert(1))',
  '![a](https://x.test/a.png "t\\" onerror=\\"alert(1)")',
  '[a](https://x.test "\' onmouseover=\'alert(1)")',
  '[a](https://x.test/"><script>alert(1)</script>)',
  "[a](https://x.test/&quot;&gt;&lt;script&gt;)",
  "<javascript:alert(1)>",
  "<https://x.test/\"onmouseover=\"alert(1)>",
  '# <img src=x onerror=alert(1)> "><script>',
  '```"><script>alert(1)</script>\ncode\n```',
  "```\n</code></pre><script>alert(1)</script>\n```",
  "`</code><script>alert(1)</script>`",
  "| <script>alert(1)</script> |\n| --- |\n| <img src=x onerror=alert(1)> |",
  "> <script>alert(1)</script>",
  "- [ ] <input autofocus onfocus=alert(1)>",
  "&lt;script&gt;alert(1)&lt;/script&gt;",
  "&#60;img src=x onerror=alert(1)&#62;",
  "[![a](javascript:1)](javascript:2)",
  "[a [b](javascript:1) c](javascript:2)",
  "[a](../../../ccviewer.sqlite) ![b](%2e%2e/%2e%2e/x.png)",
  "[a](//x.test/a) ![b](//x.test/a.png)",
  "![a](artifact://h0123456789abcdef/a/other/x.png)",
  "[ref]: javascript:alert(1)\n[a][ref]",
  "<a href='java\nscript:alert(1)'>x</a>",
  "\u0000<scr\u0000ipt>alert(1)</script>",
  "**<script>**_<img src=x onerror=alert(1)>_~~<b onfocus=x>~~",
];

describe("XSS corpus", () => {
  test("has enough payloads", () => expect(payloads.length).toBeGreaterThanOrEqual(30));

  test("no payload makes an element, attribute or address outside the lists", () => {
    for (const payload of [...payloads, payloads.join("\n\n")]) {
      for (const at of [base, undefined]) {
        const html = render(payload, at);
        expect([payload, violations(html)]).toEqual([payload, []]);
        for (const [, url] of html.matchAll(/\s(?:href|src)="([^"]*)"/g)) {
          expect(decodeEntities(url!)).not.toMatch(/^\s*(javascript|vbscript|data:text\/html|file):?/i);
        }
        // Without the values, which may well say "onerror=".
        expect(html.replace(/="[^"]*"/g, "")).not.toMatch(/<[^>]*\son[a-z]+/i);
      }
    }
  });

  test("the check can fail", () => {
    for (const html of [
      "<script>alert(1)</script>",
      '<img src="x" onerror="alert(1)">',
      '<a href="javascript:alert(1)">x</a>',
      '<img src="data:text/html,x">',
      '<img src="https://x.test/pixel.png">',
      '<p style="background:url(x)">x</p>',
      '<link rel="preload" as="image" href="https://x.test/a.png">',
    ]) {
      expect(violations(html)).not.toEqual([]);
    }
  });
});

describe("the page (spec 09 line 91)", () => {
  test("shows raw HTML as text", () => {
    expect(render("<b>x</b>")).toBe('<div class="markdown"><p>&lt;b&gt;x&lt;/b&gt;</p></div>');
  });

  test("a removed link is text with the reason, a rejected image its alt text", () => {
    expect(render("[x](javascript:1) ![the cat](javascript:1)")).toBe(
      '<div class="markdown"><p><span class="markdown-removed" title="Link removed: unsupported or unsafe address">x</span> [image: the cat]</p></div>',
    );
  });

  test("links say what they are, and open no window", () => {
    expect(render("[w](https://x.test) [f](a.md) [h](#part)", base)).toBe(
      '<div class="markdown"><p>' +
        '<a href="https://x.test/" data-link="web" title="https://x.test/" rel="noopener noreferrer">w</a> ' +
        `<a href="${base}a.md" data-link="file" rel="noopener noreferrer">f</a> ` +
        '<a href="#part" data-link="anchor" rel="noopener noreferrer">h</a></p></div>',
    );
  });

  test("a link with a title names it and where it goes", () => {
    expect(render('[w](https://x.test "Docs")')).toContain('title="Docs — https://x.test/"');
  });

  test("an image on the web is a chip that links to its host, not an image (R14)", () => {
    const link = (href: string, text: string) =>
      `<a href="${href}" data-link="web" title="${href}" rel="noopener noreferrer">${text}</a>`;
    expect(render("![the cat](https://x.test/c.png)")).toBe(
      '<div class="markdown"><p><span class="image-chip">🖼 the cat · remote image not loaded · ' +
        `${link("https://x.test/c.png", "x.test")}</span></p></div>`,
    );
    const linked = render("[![](https://img.test/b.png)](https://x.test)");
    expect(linked).toContain("remote image not loaded");
    expect(linked).toContain("🖼 image · remote image not loaded");
    expect(linked).not.toContain("img.test");
    expect(linked.match(/<a /g)).toHaveLength(1);
    expect(violations(linked)).toEqual([]);
  });

  test("bare addresses are links where asked for", () => {
    const auto = renderToStaticMarkup(createElement(Markdown, { source: "at https://x.test/a.", autolink: true }));
    expect(auto).toContain('<a href="https://x.test/a" data-link="web"');
    expect(violations(auto)).toEqual([]);
    expect(render("at https://x.test/a.")).not.toContain("<a ");
  });

  test("heading ids, code language, disabled task boxes, tight lists and alignment", () => {
    const html = render("## A b\n```go\nx\n```\n```\ny\n```\n- [x] done\n- [ ] not\n\n3. c\n\n|a|\n|:-:|\n|1|");
    expect(html).toContain('<h2 id="h-a-b">A b</h2>');
    expect(html).toContain('<pre data-lang="go"><code>x</code></pre>');
    expect(html).toContain('<pre data-lang=""><code>y</code></pre>');
    expect(html).toContain('<li class="task"><input type="checkbox" disabled="" readOnly="" checked=""/>done</li>');
    expect(html).toContain('<li class="task"><input type="checkbox" disabled="" readOnly=""/>not</li>');
    expect(html).toContain('<ol start="3"><li>c</li></ol>');
    expect(html).toContain('<th style="text-align:center">a</th>');
    expect(violations(html)).toEqual([]);
  });

  test("deeply nested text renders", () => {
    for (const source of [">".repeat(5000), "*a **a ".repeat(3000) + "b** b* ".repeat(3000), "![".repeat(3000) + "](x)".repeat(3000)]) {
      expect(violations(render(source, base))).toEqual([]);
    }
  });
});
