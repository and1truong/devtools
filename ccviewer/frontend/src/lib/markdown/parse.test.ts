import { describe, expect, test } from "bun:test";
import { type Block, type Inline, parseMarkdown } from "./parse.ts";

const base = "artifact://h0123456789abcdef/a/doc/";

// The tree in a short form, as HTML would read. Nothing is escaped: this is for
// comparing, the page is made by app/Markdown.tsx.
function inline(nodes: Inline[]): string {
  return nodes
    .map((node): string => {
      switch (node.type) {
        case "text":
          return node.text;
        case "break":
          return "<br>";
        case "code":
          return `<code>${node.text}</code>`;
        case "link":
          return node.target
            ? `<a ${node.target.kind}=${node.target.href}${node.title && ` title=${node.title}`}>${inline(node.children)}</a>`
            : `<removed>${inline(node.children)}</removed>`;
        case "image":
          if (!node.src) return `<noimage alt=${node.alt}>`;
          return `<${node.remote ? "remote" : "img"} ${node.src} alt=${node.alt}>`;
        default:
          return `<${node.type}>${inline(node.children)}</${node.type}>`;
      }
    })
    .join("");
}

function block(node: Block): string {
  switch (node.type) {
    case "heading":
      return `<h${node.level} ${node.id}>${inline(node.children)}</h${node.level}>`;
    case "paragraph":
      return `<p>${inline(node.children)}</p>`;
    case "code":
      return `<pre ${node.lang}>${node.text}</pre>`;
    case "quote":
      return `<quote>${node.children.map(block).join("")}</quote>`;
    case "list": {
      const tag = node.ordered ? `ol start=${node.start}` : "ul";
      const items = node.items.map((item) => {
        const task = item.task === null ? "" : item.task ? "[x]" : "[ ]";
        return `<li>${task}${item.children.map(block).join("")}</li>`;
      });
      return `<${tag}${node.tight ? "" : " loose"}>${items.join("")}</${node.ordered ? "ol" : "ul"}>`;
    }
    case "table": {
      const row = (cells: Inline[][]) => `<tr>${cells.map((c) => `<td>${inline(c)}</td>`).join("")}</tr>`;
      return `<table ${node.align.map(String).join(",")}>${row(node.head)}${node.rows.map(row).join("")}</table>`;
    }
    case "rule":
      return "<hr>";
  }
}

const read = (source: string) => parseMarkdown(source, { base }).blocks.map(block).join("");
const para = (source: string) => read(source).replace(/^<p>|<\/p>$/g, "");

describe("blocks (spec 09 line 91)", () => {
  test("headings 1 to 6 with ids", () => {
    expect(read("# One\n## Two\n### Three\n#### Four\n##### Five\n###### Six")).toBe(
      "<h1 h-one>One</h1><h2 h-two>Two</h2><h3 h-three>Three</h3><h4 h-four>Four</h4><h5 h-five>Five</h5><h6 h-six>Six</h6>",
    );
    expect(read("####### seven")).toBe("<p>####### seven</p>");
    expect(read("#no")).toBe("<p>#no</p>");
    expect(read("## closed ##\n# C#")).toBe("<h2 h-closed>closed</h2><h1 h-c>C#</h1>");
  });

  test("heading ids are slugs of the text and never repeat", () => {
    const { headings } = parseMarkdown(
      "# What's `new`, *here*?\n# a\n# a\n# a-1\n# a\n# !!!\n# !!!\n# Tiếng Việt: đo đạc\n## [Link](https://x.test) text\n> ## quoted\n- # listed\n```\n# not a heading\n```",
    );
    expect(headings.map((h) => h.id)).toEqual([
      "h-whats-new-here",
      "h-a",
      "h-a-1",
      "h-a-1-1",
      "h-a-2",
      "h-section",
      "h-section-1",
      "h-tiếng-việt-đo-đạc",
      "h-link-text",
      "h-quoted",
      "h-listed",
    ]);
    expect(headings[0]).toEqual({ level: 1, id: "h-whats-new-here", text: "What's new, here?" });
    expect(headings[8]!.level).toBe(2);
  });

  test("fenced code keeps its text and names its language", () => {
    expect(read("```go\nfunc a() {}\n\n  <b>*x*</b>\n```")).toBe("<pre go>func a() {}\n\n  <b>*x*</b></pre>");
    expect(read("~~~~ts extra words\n~~~\n~~~~")).toBe("<pre ts>~~~</pre>");
    expect(read("```\nnever closed\n# x")).toBe("<pre >never closed\n# x</pre>");
    expect(read("  ```\n  two\n    four\n  ```")).toBe("<pre >two\n  four</pre>");
    expect(read("text\n```\ncode\n```\nafter")).toBe("<p>text</p><pre >code</pre><p>after</p>");
    expect(read("``` not `a` fence")).toBe("<p>``` not <code>a</code> fence</p>");
  });

  test("block quotes, nested and with lines that only continue them", () => {
    expect(read("> a\n> b")).toBe("<quote><p>a\nb</p></quote>");
    expect(read("> a\nlazy\n\nout")).toBe("<quote><p>a\nlazy</p></quote><p>out</p>");
    expect(read("> > deep\n> back")).toBe("<quote><quote><p>deep\nback</p></quote></quote>");
    expect(read("> # t\n> - a\n> - b")).toBe("<quote><h1 h-t>t</h1><ul><li><p>a</p></li><li><p>b</p></li></ul></quote>");
    expect(read("> ```\n> code\n> ```\nout")).toBe("<quote><pre >code</pre></quote><p>out</p>");
  });

  test("tables with alignment, escaped bars and uneven rows", () => {
    expect(read("| a | b | c | d |\n|:--|:-:|--:|---|\n| 1 | *2* | `x\\|y` | a \\| b |\n| only |\n\nafter")).toBe(
      "<table left,center,right,null><tr><td>a</td><td>b</td><td>c</td><td>d</td></tr>" +
        "<tr><td>1</td><td><em>2</em></td><td><code>x|y</code></td><td>a | b</td></tr>" +
        "<tr><td>only</td><td></td><td></td><td></td></tr></table><p>after</p>",
    );
    expect(read("a | b\n--- | ---\n1 | 2 | 3")).toBe(
      "<table null,null><tr><td>a</td><td>b</td></tr><tr><td>1</td><td>2</td></tr></table>",
    );
    expect(read("a | b\n| --- |")).toBe("<p>a | b\n| --- |</p>");
    expect(read("a | b\nc | d")).toBe("<p>a | b\nc | d</p>");
  });

  test("unordered and ordered lists, nested", () => {
    expect(read("- a\n- b\n  - c\n    - d\n- e")).toBe(
      "<ul><li><p>a</p></li><li><p>b</p><ul><li><p>c</p><ul><li><p>d</p></li></ul></li></ul></li><li><p>e</p></li></ul>",
    );
    expect(read("3. a\n4. b\n   1. c\n5. d")).toBe(
      "<ol start=3><li><p>a</p></li><li><p>b</p><ol start=1><li><p>c</p></li></ol></li><li><p>d</p></li></ol>",
    );
    // Nested with two spaces under a number, as is often written.
    expect(read("1. a\n  - b\n2. c")).toBe("<ol start=1><li><p>a</p><ul><li><p>b</p></li></ul></li><li><p>c</p></li></ol>");
    expect(read("- a\n\n- b")).toBe("<ul loose><li><p>a</p></li><li><p>b</p></li></ul>");
    expect(read("- a\n\n  more\n- b")).toBe("<ul loose><li><p>a</p><p>more</p></li><li><p>b</p></li></ul>");
    expect(read("- a\nstill a\n\npara")).toBe("<ul><li><p>a\nstill a</p></li></ul><p>para</p>");
    expect(read("- a\n\n  ```\n  code\n\n  more\n  ```")).toBe("<ul loose><li><p>a</p><pre >code\n\nmore</pre></li></ul>");
    expect(read("- a\n1. b")).toBe("<ul><li><p>a</p></li></ul><ol start=1><li><p>b</p></li></ol>");
    expect(read("In\n1999. A year.")).toBe("<p>In\n1999. A year.</p>");
    expect(read("text\n- item")).toBe("<p>text</p><ul><li><p>item</p></li></ul>");
  });

  test("task lists", () => {
    expect(read("- [ ] todo\n- [x] done\n- [X] too\n- [y] not\n- [x]not")).toBe(
      "<ul><li>[ ]<p>todo</p></li><li>[x]<p>done</p></li><li>[x]<p>too</p></li><li><p>[y] not</p></li><li><p>[x]not</p></li></ul>",
    );
  });

  test("horizontal rules", () => {
    expect(read("---\n***\n___\n - - -")).toBe("<hr><hr><hr><hr>");
    expect(read("a\n---\nb")).toBe("<p>a</p><hr><p>b</p>");
    expect(read("--")).toBe("<p>--</p>");
  });

  test("line endings and tabs", () => {
    expect(read("# a\r\nb\rc")).toBe("<h1 h-a>a</h1><p>b\nc</p>");
    expect(read("-\ta\n\t- b")).toBe("<ul><li><p>a</p><ul><li><p>b</p></li></ul></li></ul>");
    expect(read("")).toBe("");
  });
});

describe("inline", () => {
  test("bold, italic, strikethrough", () => {
    expect(para("**b** __b__ *i* _i_ ~~s~~")).toBe(
      "<strong>b</strong> <strong>b</strong> <em>i</em> <em>i</em> <del>s</del>",
    );
    expect(para("***both***")).toBe("<em><strong>both</strong></em>");
    expect(para("**a *b* c**")).toBe("<strong>a <em>b</em> c</strong>");
    expect(para("*a **b***")).toBe("<em>a <strong>b</strong></em>");
    expect(para("snake_case_name and a * b * c and ~5 or ~10")).toBe("snake_case_name and a * b * c and ~5 or ~10");
    expect(para("**open")).toBe("**open");
    expect(para("a*b*")).toBe("a<em>b</em>");
    expect(para("*foo**bar*")).toBe("<em>foo**bar</em>");
  });

  test("code spans keep what is in them", () => {
    expect(para("`*x* <b> [a](b) &amp;`")).toBe("<code>*x* <b> [a](b) &amp;</code>");
    expect(para("`` a ` b ``")).toBe("<code>a ` b</code>");
    expect(para("`open ``x`` ")).toBe("`open <code>x</code>");
    expect(para("*`a*`")).toBe("*<code>a*</code>");
  });

  test("escapes, entities and breaks", () => {
    expect(para("\\*not\\* \\[x\\](y) \\q")).toBe("*not* [x](y) \\q");
    expect(para("&lt;b&gt; &amp;amp; &#65;&#x42; &unknown; &#0;")).toBe("<b> &amp; AB &unknown; �");
    expect(para("a  \nb\\\nc\nd")).toBe("a<br>b<br>c\nd");
  });

  test("raw HTML is text", () => {
    expect(para("<b>x</b> <!-- c -->")).toBe("<b>x</b> <!-- c -->");
    expect(read("<div>\n*a*\n</div>")).toBe("<p><div>\n<em>a</em>\n</div></p>");
    expect(parseMarkdown("<script>1</script>").blocks).toEqual([
      { type: "paragraph", children: [{ type: "text", text: "<script>1</script>" }] },
    ]);
  });

  test("links", () => {
    expect(para("[a](https://x.test/p?q=1&r=(2))")).toBe("<a web=https://x.test/p?q=1&r=(2)>a</a>");
    expect(para('[a](http://x.test "Title") [b](mailto:a@x.test \'t\')')).toBe(
      "<a web=http://x.test/ title=Title>a</a> <a web=mailto:a@x.test title=t>b</a>",
    );
    expect(para("[**b** `c`](#sec)")).toBe("<a anchor=#sec><strong>b</strong> <code>c</code></a>");
    expect(para("[a](sub/page.md#s)")).toBe(`<a file=${base}sub/page.md#s>a</a>`);
    expect(para("[a](<two words.md>)")).toBe(`<a file=${base}two%20words.md>a</a>`);
    expect(para("<https://x.test/a> <mailto:a@x.test>")).toBe(
      "<a web=https://x.test/a>https://x.test/a</a> <a web=mailto:a@x.test>mailto:a@x.test</a>",
    );
    // No link inside a link; the inner one wins.
    expect(para("[a [b](https://in.test) c](https://out.test)")).toBe(
      "[a <a web=https://in.test/>b</a> c](https://out.test)",
    );
    expect(para("[<https://in.test> c](https://out.test)")).toBe("<a web=https://out.test/>https://in.test c</a>");
    // Not links.
    expect(para("[a] (https://x.test) [b](two words) [c](")).toBe("[a] (https://x.test) [b](two words) [c](");
    // Emphasis does not cross the brackets.
    expect(para("*a [b*](https://x.test)")).toBe("*a <a web=https://x.test/>b*</a>");
  });

  test("removed links keep their text", () => {
    expect(para("[**x**](javascript:alert(1))")).toBe("<removed><strong>x</strong></removed>");
    expect(para("[x](a\\b)")).toBe("<removed>x</removed>");
    expect(para("[x](../up)")).toBe("<removed>x</removed>");
    expect(para("[x]()")).toBe("<removed>x</removed>");
  });

  test("images", () => {
    expect(para("![a *b*](pic.png)")).toBe(`<img ${base}pic.png alt=a b>`);
    expect(para("![i](https://x.test/i.png) ![d](data:image/png;base64,AAAA)")).toBe(
      "<remote https://x.test/i.png alt=i> <img data:image/png;base64,AAAA alt=d>",
    );
    expect(para("![bad](javascript:1) ![no](file:///x)")).toBe("<noimage alt=bad> <noimage alt=no>");
    expect(para("[![i](pic.png)](https://x.test)")).toBe(`<a web=https://x.test/><img ${base}pic.png alt=i></a>`);
  });

  test("only an image of the artifact itself is not remote", () => {
    const windows = "http://h0123456789abcdef.artifact.localhost/a/doc/";
    const read1 = (source: string) => parseMarkdown(source, { base: windows }).blocks.map(block).join("");
    expect(read1("![a](pic.png)")).toBe(`<p><img ${windows}pic.png alt=a></p>`);
    expect(read1(`![a](${windows}pic.png)`)).toBe(`<p><img ${windows}pic.png alt=a></p>`);
    // Another artifact, and a path that leaves this one.
    for (const url of [windows.replace("/doc/", "/other/"), `${windows}../other/`]) {
      expect(read1(`![a](${url}pic.png)`)).toStartWith("<p><remote ");
    }
    expect(parseMarkdown("![a](http://x.test/i.png)").blocks.map(block).join("")).toBe(
      "<p><remote http://x.test/i.png alt=a></p>",
    );
  });

  test("bare addresses are links only when asked for", () => {
    const auto = (source: string) =>
      parseMarkdown(source, { autolink: true }).blocks.map(block).join("").replace(/^<p>|<\/p>$/g, "");
    expect(para("see https://x.test/a")).toBe("see https://x.test/a");
    expect(auto("see https://x.test/a_b_c, then")).toBe(
      "see <a web=https://x.test/a_b_c>https://x.test/a_b_c</a>, then",
    );
    expect(auto("**http://x.test** and _https://y.test_")).toBe(
      "<strong><a web=http://x.test/>http://x.test</a></strong> and <em><a web=https://y.test/>https://y.test</a></em>",
    );
    expect(auto("the hat, http:// and xhttp://no")).toBe("the hat, http:// and xhttp://no");
    expect(auto("`http://x.test` <http://x.test>")).toBe("<code>http://x.test</code> <a web=http://x.test/>http://x.test</a>");
    // A link holds no other link.
    expect(auto("[http://a.test](http://b.test)")).toBe("<a web=http://b.test/>http://a.test</a>");
    expect(auto("![http://a.test](data:image/png;base64,AAAA)")).toBe("<img data:image/png;base64,AAAA alt=http://a.test>");
  });

  test("a transcript has no relative paths", () => {
    expect(parseMarkdown("[a](b.md) ![c](d.png)").blocks.map(block).join("")).toBe(
      "<p><removed>a</removed> <noimage alt=c></p>",
    );
  });
});

describe("large and hostile text", () => {
  const n = 20_000;
  const cases: Record<string, string> = {
    quotes: ">".repeat(n),
    "list markers": "- ".repeat(n) + "x",
    "indented lists": Array.from({ length: 300 }, (_, i) => " ".repeat(i * 2) + "- x").join("\n"),
    "open brackets": "[".repeat(n),
    "closing brackets": "[".repeat(n) + "](x)".repeat(n),
    "link openings": "[](".repeat(n),
    "angle destinations": "[](<".repeat(n),
    titles: "[](a (".repeat(n),
    "quoted titles": '[](a "'.repeat(n),
    images: "![".repeat(n) + "](x)".repeat(n),
    backticks: Array.from({ length: 600 }, (_, i) => "`".repeat(i + 1)).join("x"),
    "emphasis openers": "*a ".repeat(n),
    "emphasis closers": "a* ".repeat(n),
    "mixed delimiters": "*a_ ".repeat(n),
    "deep emphasis": "*a **a ".repeat(n) + "b** b* ".repeat(n),
    "links after brackets": "[".repeat(n) + "[a](b)".repeat(n),
    spaces: "x" + " ".repeat(10 * n) + "y\n# h" + " ".repeat(10 * n) + "#x",
    "wide table": "|".repeat(n) + "\n" + "|-".repeat(n) + "\n" + "|\n".repeat(n),
    "tall table": "|a".repeat(64) + "|\n" + "|-".repeat(64) + "|\n" + "|\n".repeat(2000),
    angles: "<http://".repeat(n),
    entities: "&".repeat(n) + "#".repeat(n),
    "same headings": "# a\n".repeat(n),
    "blank lines in a list": "- a" + "\n".repeat(n) + "  b",
    "bare addresses": "http://a.test/x ".repeat(n),
    "refused addresses": "http://" + "/http://".repeat(n),
    "address then punctuation": "http://a" + ".".repeat(10 * n),
    "bracketed addresses": "http://a)".repeat(n) + "http://[(".repeat(n),
  };
  for (const [name, source] of Object.entries(cases)) {
    test(`is read in time: ${name}`, () => {
      const started = performance.now();
      parseMarkdown(source, { base, autolink: true });
      expect(performance.now() - started).toBeLessThan(2000);
    });
  }
});
