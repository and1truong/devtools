package app

import (
	"context"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"

	"ccviewer/internal/artifactfs"
	"ccviewer/internal/artifacts"
	"ccviewer/internal/config"
	"ccviewer/internal/store"
	"ccviewer/internal/testenv"
)

// R5: the window of an artifact goes to the files of that artifact only.
func TestArtifactWindowNavigation(t *testing.T) {
	own := "artifact://" + testKey.Host("demo")
	win := "http://" + testKey.Host("demo") + ".artifact.localhost"
	for _, u := range []string{
		own + "/a/demo/",
		own + "/a/demo/index.html",
		own + "/a/demo/sub/page.html?q=1#top",
		own + "/a/demo/#section",
	} {
		for _, goos := range []string{"darwin", "windows"} {
			if !AllowArtifactNavigation(goos, testKey, "demo", u) {
				t.Errorf("%s refused %q", goos, u)
			}
		}
	}
	if !AllowArtifactNavigation("windows", testKey, "demo", win+"/a/demo/") || AllowArtifactNavigation("darwin", testKey, "demo", win+"/a/demo/") {
		t.Error("the http form of the origin is that of Windows only")
	}
	for _, u := range []string{
		"",
		own,
		own + "/",
		own + "/a/demo",
		own + "/a/demo2/",
		own + "/a/other/",
		own + "/_vendor/0123456789ab/manifest.json",
		own + "/a/demo/../other/",
		own + "/a/demo/%2e%2e/other/",
		own + "/a/demo/..%2fother/",
		own + "/a/demo/./x",
		own + ":80/a/demo/",
		"artifact://user@" + testKey.Host("demo") + "/a/demo/",
		"artifact://" + testKey.Host("other") + "/a/demo/",
		"artifact://files/a/demo/",
		// The host anyone can work out from the id (R12).
		"artifact://h2a97516c354b6884/a/demo/",
		"artifact:/a/demo/",
		"mygo://localhost/",
		"mygo://localhost/a/demo/",
		"http://mygo.localhost/",
		"https://" + testKey.Host("demo") + ".artifact.localhost/a/demo/",
		"https://example.invalid/a/demo/",
		"file:///etc/hosts",
		"about:blank",
		"about:srcdoc",
		"data:text/html,<p>x</p>",
		"blob:" + own + "/3b1e",
		"javascript:alert(1)",
		"/a/demo/",
		"%zz",
	} {
		for _, goos := range []string{"darwin", "windows"} {
			if AllowArtifactNavigation(goos, testKey, "demo", u) {
				t.Errorf("%s allowed %q", goos, u)
			}
		}
	}
}

// R13: a refused navigation to the web or to a mail address is asked about,
// with the same limits as window.open, whose gate it shares.
func TestArtifactWindowAsksAboutLinks(t *testing.T) {
	p := &fakePrompter{asking: make(chan mygo.MessageOptions), answer: make(chan bool)}
	g, pass := clockGate()
	guard := guardArtifactNavigation("darwin", testKey, "demo", nil, p, g)
	open := openHandler(nil, p, g)
	navigate := func(u string) (prevented bool) {
		e := &mygo.NavigateEvent{URL: u}
		guard(e)
		return e.DefaultPrevented()
	}
	asked := func() {
		t.Helper()
		select {
		case <-p.asking:
		case <-time.After(5 * time.Second):
			t.Fatal("no question")
		}
	}
	reply := func(yes bool) {
		t.Helper()
		p.answer <- yes
		answered(t, g)
	}
	const link, mail = "https://example.invalid/x", "mailto:a@example.invalid"

	own := ArtifactURL("darwin", testKey, "demo") + "page.html"
	if navigate(own) {
		t.Error("the artifact's own page was refused")
	}
	// Neither asked about nor let through.
	for _, u := range []string{"file:///etc/hosts", "mygo://localhost/", "data:text/html,x", ArtifactURL("darwin", testKey, "other")} {
		if !navigate(u) {
			t.Errorf("%q was let through", u)
		}
	}
	if !navigate(link) {
		t.Error("the link took the window with it")
	}
	asked()
	// While that question is open.
	if !navigate(mail) {
		t.Error("the mail address took the window with it")
	}
	open(mygo.WindowOpenRequest{URL: mail})
	reply(false)
	// Right after the Cancel.
	if !navigate(link) {
		t.Error("the link took the window with it")
	}
	pass(cancelPause)
	if !navigate(mail) {
		t.Error("the mail address took the window with it")
	}
	asked()
	reply(true)
	want := []string{"confirm " + link, "confirm " + mail, "open " + mail}
	for range 1000 {
		if len(p.log()) >= len(want) {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := p.log(); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

// R5: untrusted, with the storage of the app's windows.
func TestArtifactWindowOptions(t *testing.T) {
	for _, isolated := range []bool{false, true} {
		ws := NewWindows(isolated)
		o := ws.artifactOptions("Report")
		page := o.Page
		if !page.Untrusted || len(page.TrustedOrigins) != 0 || page.PreloadScript != "" || page.BackgroundThrottling != ws.options().Page.BackgroundThrottling || o.URL != "" || o.Title != "Report — Artifact" {
			t.Errorf("options = %+v", o)
		}
		if page.Session != ws.options().Page.Session || isolated != (page.Session != nil) {
			t.Errorf("isolated %v: session %+v", isolated, page.Session)
		}
	}
	// Refused before any window is made: this test has no application.
	if err := NewWindows(false).OpenArtifact(testKey, "../x", "x", ""); err == nil {
		t.Error("a window was opened for a bad id")
	}
	for _, file := range []string{"..", "../other/", "sub/../../x"} {
		if err := NewWindows(false).OpenArtifact(testKey, "demo", "x", file); err == nil || err.Error() != "bad path" {
			t.Errorf("a window was opened for %q: %v", file, err)
		}
	}
}

// R5: the page cannot name the window.
func TestArtifactWindowKeepsItsTitle(t *testing.T) {
	e := &mygo.TitleEvent{Title: "CC Viewer"}
	keepTitle(e)
	if !e.DefaultPrevented() {
		t.Error("the page's title went through")
	}
}

// The binding opens only what exists, and the scheme finds it, in Trash too
// (spec 09 line 95).
func TestArtifactWindowBindingAndSchemeSource(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	holder := &Holder{}
	service := NewArtifacts(holder, NewWindows(false))
	var opened []string
	var files []string
	service.show = func(key artifactfs.OriginKey, id, title, file string) error {
		if key != testKey {
			t.Error("the window got another key")
		}
		opened = append(opened, id+" "+title)
		files = append(files, file)
		return nil
	}
	if err := service.OpenWindow(ctx, "demo"); err == nil || err.Error() != "starting" {
		t.Errorf("OpenWindow before startup: %v", err)
	}
	if _, ready := holder.ArtifactSource(); ready {
		t.Error("the scheme is live before startup")
	}

	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, dir := range []string{"items", "staging"} {
		if err := os.MkdirAll(filepath.Join(d.Artifacts, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	list := artifacts.New(db.DB(), d.Artifacts, nil)
	holder.Publish(&Deps{Config: config.Config{ArtifactsDir: d.Artifacts}, Artifacts: list, OriginKey: testKey})
	page := filepath.Join(d.Root, "report.tsx")
	if err := os.WriteFile(page, []byte("// @title Q3 <report>\nexport default () => null\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := list.Create(ctx, artifacts.ArtifactCreate{Paths: []string{page}, Slug: "report"}); err != nil {
		t.Fatal(err)
	}

	source, ready := holder.ArtifactSource()
	if !ready || source.Items != filepath.Join(d.Artifacts, "items") || source.Key != testKey {
		t.Fatalf("%+v, %v", source, ready)
	}
	want := artifactfs.Record{Title: "Q3 <report>", Entry: "index.tsx", TSX: true}
	for _, state := range []string{"in use", "in Trash"} {
		if got, found, err := source.Find(ctx, "report"); err != nil || !found || got != want {
			t.Errorf("%s: %+v %v %v", state, got, found, err)
		}
		if err := service.OpenWindow(ctx, "report"); err != nil {
			t.Errorf("%s: %v", state, err)
		}
		if state == "in use" {
			if _, err := list.Trash(ctx, "report"); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, found, err := source.Find(ctx, "gone"); found || err != nil {
		t.Errorf("no record: %v %v", found, err)
	}
	if err := service.OpenWindow(ctx, "gone"); err == nil || err.Error() != "artifact not found" {
		t.Errorf("unknown: %v", err)
	}
	if err := service.OpenWindow(ctx, "New"); err == nil || err.Error() != "bad id" {
		t.Errorf("bad id: %v", err)
	}
	if got := strings.Join(opened, "; "); got != "report Q3 <report>; report Q3 <report>" {
		t.Errorf("opened %q", got)
	}

	// A file of the artifact, also in Trash; and what is none, which opens
	// nothing.
	files, opened = nil, nil
	for _, rel := range []string{"", "index.tsx", "./index.tsx"} {
		if err := service.OpenWindow(ctx, "report", rel); err != nil {
			t.Errorf("%q: %v", rel, err)
		}
	}
	if want := []string{"", "index.tsx", "index.tsx"}; !slices.Equal(files, want) {
		t.Errorf("files %q, want %q", files, want)
	}
	for _, rel := range [][]string{{"../report/index.tsx"}, {page}, {"gone.md"}, {"index.tsx", "index.tsx"}} {
		if err := service.OpenWindow(ctx, "report", rel...); err == nil || err.Error() != "bad path" {
			t.Errorf("%q: %v", rel, err)
		}
	}
	if len(opened) != 3 {
		t.Errorf("opened %q", opened)
	}
}

// S18: the path a page gives for a file of an artifact stays under that
// artifact.
func TestArtifactWindowFile(t *testing.T) {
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
		got, err := artifactFile(items, "demo", rel)
		if err != nil || got != want {
			t.Errorf("%q: %q, %v, want %q", rel, got, err, want)
			continue
		}
		// What is let through is on the artifact's own origin, and is read back
		// as the same file.
		for _, goos := range []string{"darwin", "windows"} {
			address := artifactFileURL(goos, testKey, "demo", got)
			if !AllowArtifactNavigation(goos, testKey, "demo", address) {
				t.Errorf("%q: %s is refused on %s", rel, address, goos)
			}
			u, err := url.Parse(address)
			if err != nil || u.Path != "/a/demo/"+got || u.RawQuery != "" || u.Fragment != "" {
				t.Errorf("%q: %s reads back as %+v, %v", rel, address, u, err)
			}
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
		if got, err := artifactFile(items, "demo", rel); !errors.Is(err, artifacts.ErrBadPath) {
			t.Errorf("%q: %q, %v, want bad path", rel, got, err)
		}
	}
	for _, id := range []string{"gone", "linked"} {
		if got, err := artifactFile(items, id, "private.txt"); !errors.Is(err, artifacts.ErrBadPath) {
			t.Errorf("%s: %q, %v, want bad path", id, got, err)
		}
	}
}
