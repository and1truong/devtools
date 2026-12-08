//go:build e2e && darwin

package e2e

// The TSX fixtures of the TSX tool in the real webview (spec 10 section 12,
// docs/plan/06-slices.md S20). Each goes in twice: the sources themselves, as an
// upload at /artifacts/new, and the html artifact the tool builds from them. Both
// are shown in their own untrusted artifact window, whose page the test reads.

import (
	"archive/zip"
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ccviewer/internal/artifactfs"
	"ccviewer/internal/artifacts"
	"ccviewer/internal/store"
	"ccviewer/internal/tsxvendor"
)

type tsxCase struct {
	name string
	// source is a file or a folder below tools/tsx-artifact/fixtures.
	source string
	// flags are given to the tool; zipped takes its zip instead of its folder.
	flags  []string
	zipped bool
	// title is that of both artifacts.
	title string
	// overlay is the title of the error overlay; "" for a page that starts.
	overlay string
	// warns says that the tool prints a warning for these sources.
	warns bool
	// shows is an expression for what the started page shows, with what it must
	// give for the upload and for the built artifact.
	shows, uploaded, built string
	// then is an expression that acts on the page, and the condition that follows.
	then, after string
}

const probeHelpers = `const q = (n) => document.querySelector("[data-probe=" + n + "]");
const css = (n, p) => getComputedStyle(q(n)).getPropertyValue(p);
const count = (s) => document.querySelectorAll(s).length;`

func tsxCases() []tsxCase {
	large := "cards=60 icons=60 padding=16px weight=700 swatch=13px,7px painted=true"
	charts := "total=total 138 surfaces=2 bars=8 lines=1 padding=16px icons=true"
	plain := "colour=rgb(1, 2, 3) margin=21px "
	cases := []tsxCase{
		{
			name: "large", source: "large/large-report.tsx", zipped: true, title: "Large synthetic report",
			shows: `["cards=" + count("[data-probe=card]"), "icons=" + count("#root svg"), "padding=" + css("title", "padding-top"),
				"weight=" + css("title", "font-weight"), "swatch=" + css("swatch", "width") + "," + css("swatch", "height"),
				"painted=" + (css("swatch", "background-color") !== "rgba(0, 0, 0, 0)")].join(" ")`,
			uploaded: large, built: large,
			then: `q("button").click()`, after: `q("filter").textContent === "filter: up"`,
		},
		{
			name: "charts", source: "charts", title: "Harvest Charts",
			shows: `["total=" + q("total")?.textContent, "surfaces=" + count("#root svg.recharts-surface"),
				"bars=" + count("[data-probe=bars] .recharts-bar-rectangle"), "lines=" + count("[data-probe=trend] .recharts-line-curve"),
				"padding=" + css("title", "padding-top"), "icons=" + (count("#root h1 svg") === 1)].join(" ")`,
			uploaded: charts, built: charts,
		},
		{
			// An upload always runs Tailwind; the tool was told not to.
			name: "plain", source: "plain/plain.tsx", flags: []string{"--no-tailwind"}, zipped: true, title: "Plain Styles",
			shows: `["colour=" + css("own", "color"), "margin=" + css("own", "margin-left"),
				"utility=" + css("utility", "padding-top"), "tailwind=" + !!document.getElementById("art-tailwind")].join(" ")`,
			uploaded: plain + "utility=16px tailwind=true",
			built:    plain + "utility=0px tailwind=false",
		},
	}
	for _, e := range []struct {
		name, title, overlay string
		warns                bool
	}{
		{"syntax", "Broken", "Syntax error", true},
		{"missing-package", "Today", "Missing package", true},
		{"missing-file", "Missing", "Failed to start", true},
		{"no-component", "no-component", "No component", false},
		{"runtime", "Never", "Runtime error", false},
		{"missing-icon", "Icons", "Render error", false},
	} {
		cases = append(cases, tsxCase{
			name: e.name, source: "errors/" + e.name + ".tsx", title: e.title, overlay: e.overlay, warns: e.warns,
			zipped: e.name == "syntax",
		})
	}
	return cases
}

// buildTSX runs the tool as a user does, through its wrapper script, with no
// setting of whoever runs the test.
func buildTSX(t *testing.T, a *App, source, out string, flags []string) (stderr string) {
	t.Helper()
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	wrapper, err := filepath.Abs(filepath.Join("..", "..", "tools", "tsx-artifact", "make-artifact"))
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(a.Root, "home")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, wrapper, append([]string{source, "--out", out}, flags...)...)
	cmd.Dir = a.Root
	cmd.Env = []string{"HOME=" + home, "PATH=" + filepath.Dir(bun) + ":/usr/bin:/bin"}
	var outText, errText bytes.Buffer
	cmd.Stdout, cmd.Stderr = &outText, &errText
	if err := cmd.Run(); err != nil {
		t.Fatalf("make-artifact %s: %v\n%s%s", source, err, outText.String(), errText.String())
	}
	t.Logf("make-artifact %s:\n%s%s", source, errText.String(), outText.String())
	return errText.String()
}

// filesIn counts the files of a folder, or of a zip.
func filesIn(t *testing.T, path string) int {
	t.Helper()
	if strings.HasSuffix(path, ".zip") {
		z, err := zip.OpenReader(path)
		if err != nil {
			t.Fatal(err)
		}
		defer z.Close()
		return len(z.File)
	}
	count := 0
	if err := filepath.WalkDir(path, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			count++
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return count
}

// seedTSX puts both artifacts of every case into the data of the run, through
// the artifacts service, as an upload goes. It returns the origin key.
func seedTSX(t *testing.T, a *App, cases []tsxCase) (key artifactfs.OriginKey) {
	t.Helper()
	ctx := context.Background()
	for _, dir := range []string{"items", "staging"} {
		if err := os.MkdirAll(filepath.Join(a.Artifacts, dir), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	db, err := store.Open(ctx, filepath.Join(a.Data, "ccviewer.sqlite"))
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	defer func() {
		if err := db.Close(); err != nil {
			t.Errorf("harness: %v", err)
		}
	}()
	service := artifacts.New(db.DB(), a.Artifacts, nil)
	create := func(id, path, kind, title string) artifacts.ArtifactCreated {
		t.Helper()
		created, err := service.Create(ctx, artifacts.ArtifactCreate{Paths: []string{path}, Slug: id})
		if err != nil || created.Artifact.ID != id {
			t.Fatalf("harness: seeding %s: %+v: %v", id, created, err)
		}
		if created.Artifact.Kind != kind || created.Artifact.Title != title {
			t.Errorf("%s: kind %q title %q, want %q %q", id, created.Artifact.Kind, created.Artifact.Title, kind, title)
		}
		return created
	}
	for _, c := range cases {
		source, err := filepath.Abs(filepath.Join("..", "..", "tools", "tsx-artifact", "fixtures", filepath.FromSlash(c.source)))
		if err != nil {
			t.Fatal(err)
		}
		create(c.name+"-direct", source, artifacts.KindTSX, c.title)

		out := filepath.Join(a.Root, "cli", c.name)
		flags := slices.Clone(c.flags)
		upload := out
		if c.zipped {
			flags, upload = append(flags, "--zip"), out+".zip"
		}
		stderr := buildTSX(t, a, source, out, flags)
		if got := strings.Contains(stderr, "WARNING "); got != c.warns {
			t.Errorf("%s: the tool warned: %v, want %v\n%s", c.name, got, c.warns, stderr)
		}
		created := create(c.name+"-cli", upload, artifacts.KindHTML, c.title)
		// The app takes every file the tool wrote.
		if want := filesIn(t, upload); created.Artifact.Files != want {
			t.Errorf("%s: %d files stored, the tool wrote %d (notes: %q)", c.name, created.Artifact.Files, want, created.Notes)
		}
	}
	secret, err := db.OriginKey(ctx)
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	if key, err = artifactfs.NewOriginKey(secret); err != nil {
		t.Fatalf("harness: %v", err)
	}
	return key
}

func TestTSXArtifacts(t *testing.T) {
	if os.Getenv("CCV_E2E") != "1" {
		t.Skip("set CCV_E2E=1: this test opens windows")
	}
	bundle, err := tsxvendor.Load(tsxvendor.Dist())
	if err != nil {
		t.Fatalf("harness: %v (run make vendor)", err)
	}
	cases := tsxCases()
	var key artifactfs.OriginKey
	a := startFor(t, 5*time.Minute, func(a *App) { key = seedTSX(t, a, cases) })
	main := mainWindow(t, a)

	for _, c := range cases {
		for _, how := range []string{"direct", "cli"} {
			id := c.name + "-" + how
			t.Run(id, func(t *testing.T) {
				origin := "artifact://" + key.Host(id)
				window := openArtifact(t, a, main, id, origin+"/a/"+id+"/", c.title)
				want := c.uploaded
				// The upload takes the shared bundle of the app; the built
				// artifact only the one it carries.
				vendor, other := origin+"/_vendor/"+bundle.Hash+"/", origin+"/a/"+id+"/vendor/"
				if how == "cli" {
					want, vendor, other = c.built, other, vendor
				}
				checkTSXPage(t, a, window, c, want)

				requests := Lines[request](a, "requests.log")
				if !slices.ContainsFunc(requests, func(r request) bool { return r.URL == vendor+"runtime.js" && r.Status == 200 }) {
					t.Errorf("%sruntime.js was not served", vendor)
				}
				for _, r := range requests {
					if strings.HasPrefix(r.URL, other) {
						t.Errorf("also asked for %s", r.URL)
					}
				}
				closeArtifact(t, a, window)
			})
		}
	}

	if hits := Lines[hit](a, "canary.log"); len(hits) != 0 {
		t.Errorf("the canary was called: %+v", hits)
	}
	if prompts := Lines[prompt](a, "prompts.log"); len(prompts) != 0 {
		t.Errorf("the app was asked about links or downloads: %+v", prompts)
	}
	checkNoTCP(t, a)
}

// openArtifact has the app's page open the window of an artifact.
func openArtifact(t *testing.T, a *App, main int, id, url, title string) int {
	t.Helper()
	if err := a.Eval(main, `window.mygo.call("Artifacts.OpenWindow", "`+id+`").then(() => true)`, nil); err != nil {
		t.Fatalf("opening the window of %s: %v", id, err)
	}
	var found Window
	if !Poll(15*time.Second, func() bool {
		windows, err := a.Windows()
		i := slices.IndexFunc(windows, func(w Window) bool { return w.URL == url })
		if err != nil || i < 0 {
			return false
		}
		found = windows[i]
		return true
	}) {
		t.Fatalf("no window at %s", url)
	}
	if want := title + " — Artifact"; found.Title != want {
		t.Errorf("window title %q, want %q", found.Title, want)
	}
	return found.ID
}

func closeArtifact(t *testing.T, a *App, window int) {
	t.Helper()
	// The page may be gone before it can answer.
	err := a.Eval(window, `(setTimeout(() => window.close()), true)`, nil)
	if !Poll(10*time.Second, func() bool {
		windows, werr := a.Windows()
		return werr == nil && !slices.ContainsFunc(windows, func(w Window) bool { return w.ID == window })
	}) {
		t.Fatalf("harness: the artifact window did not close: %v", err)
	}
}

// checkTSXPage waits for the ready signal of the page (spec 10 section 10) and
// checks what the page shows.
func checkTSXPage(t *testing.T, a *App, window int, c tsxCase, want string) {
	t.Helper()
	if err := a.Wait(window, `document.documentElement.dataset.ready !== undefined`, 20*time.Second); err != nil {
		t.Fatalf("no ready signal: %v", err)
	}
	var state struct{ Ready, Overlay, Detail string }
	read := func() {
		t.Helper()
		if err := a.Eval(window, `({ ready: document.documentElement.dataset.ready,
			overlay: document.querySelector("#art-err h1")?.textContent ?? "",
			detail: document.querySelector("#art-err pre")?.textContent.slice(0, 2000) ?? "" })`, &state); err != nil {
			t.Fatal(err)
		}
	}
	read()
	ready := "1"
	if c.overlay != "" {
		ready = "error"
	}
	if state.Ready != ready || state.Overlay != c.overlay {
		t.Fatalf("data-ready %q overlay %q, want %q %q\n%s", state.Ready, state.Overlay, ready, c.overlay, state.Detail)
	}
	t.Logf("data-ready=%q overlay=%q %s", state.Ready, state.Overlay, strings.SplitN(state.Detail, "\n", 2)[0])
	if c.shows == "" {
		return
	}
	// What a library draws from its effects, and the styles of classes it adds,
	// come a moment after the ready signal.
	var got string
	var last error
	Poll(5*time.Second, func() bool {
		last = a.Eval(window, "(() => {"+probeHelpers+"\nreturn "+c.shows+";})()", &got)
		return last == nil && got == want
	})
	if last != nil || got != want {
		t.Errorf("the page shows %q, want %q: %v", got, want, last)
	}
	t.Log(got)
	if c.then != "" {
		if err := a.Eval(window, "(() => {"+probeHelpers+"\n"+c.then+";return true;})()", nil); err != nil {
			t.Fatal(err)
		}
		if err := a.Wait(window, "(() => {"+probeHelpers+"\nreturn "+c.after+";})()", 5*time.Second); err != nil {
			t.Error(err)
		}
	}
	// Nothing went wrong after the first render either.
	read()
	if state.Overlay != "" {
		t.Errorf("an overlay came later: %q\n%s", state.Overlay, state.Detail)
	}
}
