package appcore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"devtools/core/artifacts"
)

// S18: the path a page gives for a file of an artifact stays under that
// artifact.
func TestArtifactFile(t *testing.T) {
	root := t.TempDir()
	items := filepath.Join(root, "items")
	write := func(name string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{
		"private.txt",
		"items/outside.txt",
		"items/other/index.html",
		"items/demo/index.md",
		"items/demo/sub/page.html",
		"items/demo/sub/index.html",
		"items/demo/bare/x.txt",
		"items/demo/a b #1?%2e.md",
		"items/demo/báo cáo.md",
		"items/demo/..dots",
	} {
		write(name)
	}
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(items, "demo", name)); err != nil {
			t.Fatal(err)
		}
	}
	link(filepath.Join(root, "private.txt"), "absolute.txt")
	link(filepath.Join("..", "outside.txt"), "up.txt")
	link(filepath.Join("..", "other"), "neighbor")
	// A folder of an artifact that is itself a link out of items.
	if err := os.Symlink(filepath.Join(items, "demo", "..", ".."), filepath.Join(items, "linked")); err != nil {
		t.Fatal(err)
	}

	for rel, want := range map[string]string{
		"":                        "",
		"index.md":                "index.md",
		"./index.md":              "index.md",
		"sub/page.html":           "sub/page.html",
		"sub//page.html":          "sub/page.html",
		"sub/../index.md":         "index.md",
		"sub/":                    "sub/",
		"a b #1?%2e.md":           "a b #1?%2e.md",
		"báo cáo.md":              "báo cáo.md",
		"..dots":                  "..dots",
		"bare/../sub/./page.html": "sub/page.html",
	} {
		got, err := ArtifactFile(items, "demo", rel)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v, want %q", rel, got, err, want)
			continue
		}
	}
	for _, rel := range []string{
		".",
		"./",
		"sub/..",
		"..",
		"../",
		"../outside.txt",
		"../other/index.html",
		"../../private.txt",
		"sub/../../outside.txt",
		"/etc/hosts",
		filepath.Join(items, "demo", "index.md"),
		"//other/index.html",
		"..\\outside.txt",
		"sub\\page.html",
		"index.md\x00",
		"\x00",
		"%2e%2e/outside.txt",
		"%2e%2e%2foutside.txt",
		"artifact://files/a/other/index.html",
		"https://example.invalid/",
		"file:///etc/hosts",
		"index.md?x=1",
		"index.md#top",
		"missing.md",
		"sub",
		"bare/",
		"index.md/",
		"index.md/x",
		"absolute.txt",
		"up.txt",
		"neighbor/index.html",
		"neighbor/",
		string([]byte{0xff, 0xfe}),
		strings.Repeat("a/", 5000) + "x",
	} {
		if got, err := ArtifactFile(items, "demo", rel); !errors.Is(err, artifacts.ErrBadPath) {
			t.Errorf("%q: %q, %v, want bad path", rel, got, err)
		}
	}
	for _, id := range []string{"gone", "linked"} {
		if got, err := ArtifactFile(items, id, "private.txt"); !errors.Is(err, artifacts.ErrBadPath) {
			t.Errorf("%s: %q, %v, want bad path", id, got, err)
		}
	}
}
