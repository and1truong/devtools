package artifacts

// What Inspect tells the create form, apart from what the import itself needs
// (import_test.go).

import (
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The title the form starts with (spec 09 line 73).
func TestInspectTitle(t *testing.T) {
	f := newFixture(t)
	long := strings.Repeat("é", 250)
	for _, tc := range []struct {
		what, path, want string
	}{
		{"HTML title", f.file("a.html", "<title> Sales &amp; costs </title>"), "Sales & costs"},
		{"HTML file name", f.file("Q3 report.HTM", "<p>x</p>"), "Q3 report"},
		{"HTML folder name", f.folder("site", map[string]string{"index.html": "<p>x</p>"}), "site"},
		{"HTML zip name", f.zipFile("pack.zip", plain("index.html", "<p>x</p>")), "pack"},
		{"Markdown heading", f.file("a.md", "text\n# The heading\n"), "The heading"},
		{"Markdown without one", f.file("notes.md", "text"), ""},
		{"TSX @title", f.file("a.tsx", "// @title Ramp\nexport default function Chart() {}"), "Ramp"},
		{"TSX export", f.file("a.tsx", "export default function RampUp() {}"), "Ramp Up"},
		{"TSX file name", f.file("burndown.tsx", "export default function App() {}"), "burndown"},
		{"TSX app", f.file("App.tsx", "const x = 1"), ""},
		{"TSX main", f.file("main.jsx", "const x = 1"), ""},
		{"TSX index", f.file("index.tsx", "const x = 1"), ""},
		{"TSX folder of one", f.folder("dash", map[string]string{"index.tsx": "// @title Told"}), ""},
		{"TSX zip of one", f.zipFile("dash.zip", plain("index.tsx", "export default function Dash() {}")), ""},
		{"TSX folder", f.folder("dash", map[string]string{"index.tsx": "// @title Told", "a.ts": ""}), "Told"},
		{"TSX folder that says nothing", f.folder("dash", map[string]string{"index.tsx": "x()", "a.ts": ""}), "dash"},
		{"cut", f.file("a.md", "# "+long), strings.Repeat("é", 200)},
	} {
		got, err := f.Inspect(ctx, []string{tc.path})
		if err != nil || got.Title != tc.want {
			t.Errorf("%s: title %q, %v, want %q", tc.what, got.Title, err, tc.want)
		}
	}
}

func TestInspectPreviews(t *testing.T) {
	f := newFixture(t)
	inspect := func(path string) ArtifactInspection {
		t.Helper()
		got, err := f.Inspect(ctx, []string{path})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}

	html := inspect(f.file("a.html", "\ufeff<p>x</p><script>1</script>"))
	if html.PreviewHTML != "<p>x</p><script>1</script>" || html.MDPreview != nil || html.TSXHead != "" {
		t.Errorf("html: %s", asJSON(t, html))
	}
	// The entry, not another page of the folder.
	site := inspect(f.folder("s", map[string]string{"Index.HTML": "<b>entry</b>", "a.html": "other"}))
	if site.PreviewHTML != "<b>entry</b>" {
		t.Errorf("folder: %q", site.PreviewHTML)
	}

	md := inspect(f.file("a.md", "# T\n\nPara.\n\n## One\n"))
	if p := md.MDPreview; p == nil || p.Title != "T" || p.Para != "Para." || !slices.Equal(p.Heads, []string{"One"}) ||
		md.PreviewHTML != "" || md.TSXHead != "" {
		t.Errorf("md: %s", asJSON(t, md))
	}

	var lines []string
	for i := range 30 {
		lines = append(lines, "// line "+strconv.Itoa(i+1))
	}
	tsx := inspect(f.zipFile("c.zip", plain("index.tsx", strings.Join(lines, "\r\n")), plain("a.ts", "1")))
	if tsx.TSXHead != strings.Join(lines[:18], "\n") || tsx.PreviewHTML != "" || tsx.MDPreview != nil {
		t.Errorf("tsx: %q", tsx.TSXHead)
	}
	if short := inspect(f.file("s.tsx", "a\nb\n")); short.TSXHead != "a\nb" {
		t.Errorf("short: %q", short.TSXHead)
	}
}

// The preview is the first 1 MiB, without a character cut in half.
func TestInspectPreviewIsBounded(t *testing.T) {
	f := newFixture(t)
	const limit = 1 << 20
	for _, tc := range []struct {
		what, content string
		want          int
	}{
		{"as long as the limit", strings.Repeat("a", limit), limit},
		{"longer", strings.Repeat("a", limit+100), limit},
		{"two bytes cut", strings.Repeat("a", limit-1) + "é", limit - 1},
		{"two bytes that fit", strings.Repeat("a", limit-2) + "é and more", limit},
		{"four bytes cut after one", strings.Repeat("a", limit-1) + "\U0001F600", limit - 1},
		{"four bytes cut after three", strings.Repeat("a", limit-3) + "\U0001F600", limit - 3},
	} {
		got, err := f.Inspect(ctx, []string{f.file("a.html", tc.content)})
		if err != nil || len(got.PreviewHTML) != tc.want || strings.ContainsRune(got.PreviewHTML, '�') {
			t.Errorf("%s: %d bytes, %v, want %d", tc.what, len(got.PreviewHTML), err, tc.want)
		}
	}
	got, err := f.Inspect(ctx, []string{f.file("latin1.html", "Caf\xe9")})
	if err != nil || got.PreviewHTML != "Caf�" {
		t.Errorf("latin1: %q, %v", got.PreviewHTML, err)
	}
}
