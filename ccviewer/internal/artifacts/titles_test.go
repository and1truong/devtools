package artifacts

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// The table is shared with the TSX tool: "title" is what the content alone
// gives, before any fallback.
func TestTSXTitleTable(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "tsx-titles.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Name, Source, Title string }
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 20 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, c := range cases {
		if got := cleanDerived(tsxTitle([]byte(c.Source))); got != c.Title {
			t.Errorf("%s: %q, want %q", c.Name, got, c.Title)
		}
	}
}

func TestDeriveTitle(t *testing.T) {
	long := strings.Repeat("é", 250)
	for _, c := range []struct {
		kind, content, origin, want string
	}{
		{KindHTML, "<html><head><title>Weekly\n  report &amp; notes</title>", "a.html", "Weekly report & notes"},
		{KindHTML, `<TITLE data-x="1">Upper</TITLE >`, "a.html", "Upper"},
		{KindHTML, "<!-- <title>old</title> --><script>s='<title>js</title>'</script><title>Real</title>", "a.html", "Real"},
		{KindHTML, "<style>/* <title>css</title> */</style><p>x", "Sales.HTM", "Sales"},
		{KindHTML, "<titles>no</titles><title></title>", "page.html", "page"},
		{KindHTML, strings.Repeat(" ", maxHTMLTitleScan) + "<title>far</title>", "near.html", "near"},
		{KindHTML, "<title>" + long + "</title>", "a.html", strings.Repeat("é", 200)},
		{KindHTML, "", "", untitled},
		{KindHTML, "", ".html", untitled},
		{KindHTML, "", "my.site", "my.site"},
		{KindHTML, "", "bundle.ZIP", "bundle"},
		{KindMarkdown, "\ufeffintro\r\n## no\r\n# The Plan\r\n", "a.md", "The Plan"},
		{KindMarkdown, "```sh\n# a comment\n```\n~~~~\n# another\n~~~\n# still\n~~~~\n#no\n# Yes\n", "a.md", "Yes"},
		{KindMarkdown, "#  \n", "notes.md", "notes"},
		{KindTSX, "export default function App() {}", "dash.tsx", "dash"},
		{KindTSX, "export default function App() {}", "Index.tsx", untitled},
		{KindTSX, "export default function App() {}", "index.jsx", untitled},
		{KindTSX, "// @title Kept", "index.tsx", "Kept"},
		// Only TSX leaves "index" out.
		{KindHTML, "", "index.html", "index"},
	} {
		if got := deriveTitle(c.kind, []byte(c.content), c.origin); got != c.want {
			t.Errorf("deriveTitle(%s, %.60q, %q) = %q, want %q", c.kind, c.content, c.origin, got, c.want)
		}
	}
}

// Content is whatever the user brings: reading it for a title stays cheap.
func TestTitleOfHostileContent(t *testing.T) {
	start := time.Now()
	for _, unit := range []string{"/*", "'", `"`, "`", "\\", "<!--", "<script", "<title>", "[", "export {"} {
		content := []byte(strings.Repeat(unit, maxEntryRead/len(unit)))
		for _, kind := range []string{KindHTML, KindMarkdown, KindTSX} {
			if got := deriveTitle(kind, content, "x"); utf8.RuneCountInString(got) > maxTitleRunes {
				t.Errorf("%q, %s: title of %d characters", unit, kind, utf8.RuneCountInString(got))
			}
		}
		markdownPreview(content)
	}
	if d := time.Since(start); d > 30*time.Second {
		t.Errorf("took %v", d)
	}
}

func TestMarkdownPreview(t *testing.T) {
	doc := "\ufeff# The **Plan** for `v2`\r\n\r\n> quoted\r\n| a | b |\r\n- item\r\n* item\r\n1. one\r\n2026 was long\r\n" +
		"```\r\nnot this\r\n## nor this\r\n```\r\n```inline``` stays\r\n" +
		"## [First](http://x/a_(b)) part\r\n#### too deep\r\n" +
		"See [the _guide_][g] and [![badge](b.png)](c) > now.\r\n" +
		"### Second\r\n## Third\r\n## Fourth\r\n# Not the title\r\nlater text\r\n"
	got := markdownPreview([]byte(doc))
	want := MDPreview{
		Title: "The Plan for v2",
		Heads: []string{"First part", "Second", "Third"},
		Para:  "inline stays",
	}
	if got.Title != want.Title || got.Para != want.Para || !slices.Equal(got.Heads, want.Heads) {
		t.Errorf("preview = %+v, want %+v", got, want)
	}
	got = markdownPreview([]byte("See [the _guide_][g] and [![badge](b.png)](c) > now.\n"))
	if got.Para != "See the guide and badge  now." {
		t.Errorf("para = %q", got.Para)
	}
}

func TestMarkdownPreviewBounds(t *testing.T) {
	long := strings.Repeat("đ", 1000)
	got := markdownPreview([]byte("# " + long + "\n## " + long + "\n" + long + "\n"))
	if n := utf8.RuneCountInString(got.Title); n != 200 {
		t.Errorf("title of %d", n)
	}
	if n := utf8.RuneCountInString(got.Heads[0]); n != 200 {
		t.Errorf("heading of %d", n)
	}
	if n := utf8.RuneCountInString(got.Para); n != 300 {
		t.Errorf("para of %d", n)
	}
	// Only the first 1 MiB counts.
	got = markdownPreview([]byte(strings.Repeat("\n", maxEntryRead) + "# Beyond\n"))
	if got.Title != "" || got.Heads == nil || len(got.Heads) != 0 || got.Para != "" {
		t.Errorf("preview = %+v", got)
	}
}
