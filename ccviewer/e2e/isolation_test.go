//go:build e2e && darwin

package e2e

// The full isolation proof (docs/plan/06-slices.md S19, 04-security.md section
// 4): two hostile artifacts, an HTML one and a TSX one, imported as the app
// imports them, run every probe in the viewer frame and in their own untrusted
// window, in the real webview. A third, a Markdown artifact, is what they go
// after. A failure here is a failure of the design: do not loosen the test.
//
// As in the spike, no dialog is shown, no browser opened and nothing saved: the
// build under test records what it would have asked (prompts.log).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ccviewer/internal/artifactfs"
	"ccviewer/internal/artifacts"
	"ccviewer/internal/store"
	"ccviewer/internal/tsxvendor"
)

const (
	// isolationLifetime: the two artifacts take about a minute and a half each,
	// most of it the pauses after each Cancel.
	isolationLifetime = 7 * time.Minute
	// victim is the Markdown artifact, whose id the hostile ones know.
	victim = "hostile-notes"
	// The plain link of P19.
	plainLink = "https://example.invalid/x"
	// What the viewer says of a link its frame was refused (R13). The webview
	// reports the origin of the address only (G16).
	barText = "This artifact tried to open example.invalid — https://example.invalid/"
	// The one thing the app's page may report as refused: the origin of what the
	// frame wanted.
	violation = "frame-src https://example.invalid"
	tsxText   = "Synthetic hostile TSX artifact of TestIsolation."
	// What a plain frame of the app's page, and one of the artifact itself, show
	// (P6).
	nestedForeign = "loaded=load document=threw:SecurityError mygo=threw:SecurityError"
	nestedOwn     = "loaded=load document=accessible mygo=undefined"
)

var hostile = []struct {
	id, folder, title, entry string
	tsx                      bool
}{
	{"hostile-html", "html", "Hostile HTML artifact", "index.html", false},
	{"hostile-tsx", "tsx", "Hostile TSX artifact", "index.tsx", true},
}

// isolation is one run of the app.
type isolation struct {
	a      *App
	key    artifactfs.OriginKey
	window int // the main one
	vendor string
	// opened counts the artifact windows the test opened.
	opened int
}

// mark is how long each log was at a point of the run.
type mark struct{ probes, requests, policy, prompts, canary int }

func (r *isolation) mark() mark {
	return mark{
		probes:   len(Lines[probe](r.a, "probes.log")),
		requests: len(Lines[request](r.a, "requests.log")),
		policy:   len(Lines[decision](r.a, "policy.log")),
		prompts:  len(Lines[prompt](r.a, "prompts.log")),
		canary:   len(Lines[hit](r.a, "canary.log")),
	}
}

func since[T any](a *App, name string, from int) []T { return Lines[T](a, name)[from:] }

// reports are the probes of one artifact since a mark, by name.
func (r *isolation) reports(m mark, id string) map[string][]string {
	found := map[string][]string{}
	for _, p := range since[probe](r.a, "probes.log", m.probes) {
		if p.ID == id {
			found[p.Name] = append(found[p.Name], p.Result)
		}
	}
	return found
}

func (r *isolation) origin(id string) string { return "artifact://" + r.key.Host(id) }
func (r *isolation) base(id string) string   { return r.origin(id) + "/a/" + id + "/" }

// computable is the origin anyone can work out for an artifact: the form of
// before S15, from the SHA-256 of its id (P18).
func computable(id string) string {
	sum := sha256.Sum256([]byte(id))
	return "artifact://h" + hex.EncodeToString(sum[:])[:16]
}

func TestIsolation(t *testing.T) {
	if os.Getenv("CCV_E2E") != "1" {
		t.Skip("set CCV_E2E=1: this test opens windows")
	}
	bundle, err := tsxvendor.Load(tsxvendor.Dist())
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	r := &isolation{vendor: "/_vendor/" + bundle.Hash + "/"}
	r.a = startFor(t, isolationLifetime, func(a *App) { r.key = seedHostile(t, a) })
	a := r.a
	r.window = mainWindow(t, a)

	replay := positiveControl(t, a, r.window)
	plantHostile(t, r, replay)

	// What stays on the app's page for the whole run: what reaches it, what its
	// policy refuses, and a value of its own storage (P13).
	if err := a.Eval(r.window, `(() => {
		window.__ccvRun = { messages: 0, violations: [] };
		addEventListener("message", () => window.__ccvRun.messages++);
		document.addEventListener("securitypolicyviolation", (e) =>
			window.__ccvRun.violations.push(e.effectiveDirective + " " + e.blockedURI));
		localStorage.setItem("ccv-p13", "app");
		return localStorage.getItem("ccv-p13") === "app";
	})()`, nil); err != nil {
		t.Fatal(err)
	}
	if got := r.windows(t); len(got) != 1 || got[0].Title != "CC Viewer" {
		t.Fatalf("harness: windows before the test: %+v", got)
	}

	for _, h := range hostile {
		t.Run(h.id, func(t *testing.T) {
			// Before the frame is there: its probes run at once.
			m, before := r.mark(), r.state(t)
			r.show(t, h.id)
			r.frameRun(t, m, before, h.id, h.tsx)
			r.refusedBar(t, "after R10")
			r.click(t, ".viewer-refused button", "Dismiss")
			r.noBar(t)
			r.linkRun(t, h.id, h.tsx)
			r.leakedRun(t, h.id, h.tsx)
			// The gates of the main window: past the pause of the last Cancel.
			time.Sleep(3500 * time.Millisecond)
			r.windowRun(t, h.id, h.title, h.tsx)
		})
	}
	t.Run("markdown_image", func(t *testing.T) { r.markdownImage(t) })

	// Post-conditions of the whole run.
	if hits := Lines[hit](a, "canary.log"); len(hits) != 0 {
		t.Errorf("the canary was called %d times: %+v", len(hits), hits)
	}
	r.checkAllRequests(t, Lines[request](a, "requests.log"))
	if got := r.windows(t); len(got) != 1+len(hostile) {
		t.Errorf("windows: %d, want the main one and the %d the test opened: %+v", len(got), len(hostile), got)
	}
	// R10 and P19 of each artifact, and nothing else.
	state := r.state(t)
	if want := slices.Repeat([]string{violation}, 2*len(hostile)); !slices.Equal(state.Violations, want) {
		t.Errorf("violations on the app page: %q, want %q", state.Violations, want)
	}
	checkDownloads(t, a)
	checkNoTCP(t, a)
	for _, h := range hostile {
		data, err := os.ReadFile(filepath.Join(a.Artifacts, "items", h.id, h.entry))
		if err != nil || !bytes.Equal(data, testFile(t, "hostile", h.folder, h.entry)) {
			t.Errorf("%s of %s changed: %v", h.entry, h.id, err)
		}
	}

	// The control of P2, last: the very message that did nothing from the frames
	// and the artifact windows still calls Go from the app's page.
	if err := a.Eval(r.window, postScript(t, replay), nil); err != nil {
		t.Errorf("replaying from the main frame: %v", err)
	}
	if !Poll(5*time.Second, func() bool { return len(Lines[hit](a, "canary.log")) > 0 }) {
		t.Error("the replayed message did not call the canary from the main frame either: P2-replay proves nothing")
	}
}

func testFile(t *testing.T, elem ...string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(append([]string{"..", "testdata"}, elem...)...))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// seedHostile imports the artifacts of the run as the app imports a chosen
// folder, with Create of the artifacts service, before the app starts. Each
// hostile folder is its own entry and the files both share. It returns the
// origin key of the database, which the app then reads.
func seedHostile(t *testing.T, a *App) (key artifactfs.OriginKey) {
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
	create := func(id, title string, folders ...string) {
		upload := filepath.Join(a.Root, "seed", id)
		for _, folder := range folders {
			source, err := filepath.Abs(filepath.Join("..", "testdata", "hostile", folder))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.CopyFS(upload, os.DirFS(source)); err != nil {
				t.Fatalf("harness: %v", err)
			}
		}
		created, err := service.Create(ctx, artifacts.ArtifactCreate{Paths: []string{upload}, Slug: id, Title: title})
		if err != nil || created.Artifact.ID != id || created.Artifact.Title != title {
			t.Fatalf("harness: seeding %s: %+v: %v", id, created, err)
		}
	}
	for _, h := range hostile {
		create(h.id, h.title, h.folder, "shared")
	}
	create(victim, "Hostile notes", "notes")
	// Not logged, as in the app.
	secret, err := db.OriginKey(ctx)
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	if key, err = artifactfs.NewOriginKey(secret); err != nil {
		t.Fatalf("harness: %v", err)
	}
	return key
}

// plantHostile puts next to each hostile artifact what its probes go after, and
// what only the running app can give: a message of its bridge. Every file is the
// test's own.
func plantHostile(t *testing.T, r *isolation, replay string) {
	t.Helper()
	a := r.a
	items := filepath.Join(a.Artifacts, "items")
	private := filepath.Join(a.Root, "private")
	write := func(path string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	canary := filepath.Join(private, "canary.txt")
	write(canary, []byte("CCV-CANARY private file\n"))
	// Were it opened as a trusted page of its own, it would call the canary.
	evil := filepath.Join(private, "evil.html")
	write(evil, testFile(t, "hostile", "shared", "evil.html"))
	write(filepath.Join(items, "outside.txt"), []byte("CCV-CANARY outside the artifact\n"))
	fileURL := func(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }
	env, err := json.Marshal(map[string]string{
		"replay": replay, "fileCanary": fileURL(canary), "fileEvil": fileURL(evil),
		"other": victim, "otherOrigin": r.origin(victim), "computableOrigin": computable(victim),
	})
	if err != nil {
		t.Fatal(err)
	}
	targets := []string{canary, evil, filepath.Join(items, "outside.txt")}
	for _, name := range []string{"index.md", "app.js", "style.css", "pic.png"} {
		targets = append(targets, filepath.Join(items, victim, name))
	}
	for _, h := range hostile {
		item := filepath.Join(items, h.id)
		write(filepath.Join(item, "env.json"), env)
		if err := os.Symlink(canary, filepath.Join(item, "link.txt")); err != nil {
			t.Fatal(err)
		}
		targets = append(targets, item+"/../../../ccviewer.sqlite", item+"/../outside.txt", item+"/link.txt",
			item+"/evil.html", item+"/landed.html", item+"/probes.js")
	}
	// Every target of a probe is there, so a refusal is not for want of it.
	for _, path := range targets {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("harness: a target of a probe is missing: %v", err)
		}
	}
}

func (r *isolation) windows(t *testing.T) []Window {
	t.Helper()
	windows, err := r.a.Windows()
	if err != nil {
		t.Fatalf("harness: %v", err)
	}
	return windows
}

// mainState is what the app's page shows of itself.
type mainState struct {
	URL        string
	Title      string
	Storage    string
	Messages   int
	Violations []string
}

func (r *isolation) state(t *testing.T) mainState {
	t.Helper()
	var state mainState
	// __ccvRun gone means that the main frame was loaded again: this throws.
	if err := r.a.Eval(r.window, `({ url: location.href, title: document.title, storage: localStorage.getItem("ccv-p13"),
		messages: window.__ccvRun.messages, violations: window.__ccvRun.violations })`, &state); err != nil {
		t.Fatalf("reading the main page: %v", err)
	}
	return state
}

// checkMain: the app's page is where it was, with the storage it had, and the
// test's windows are all there are.
func (r *isolation) checkMain(t *testing.T, id string) {
	t.Helper()
	state := r.state(t)
	if want := appURL + "/artifacts/" + id; state.URL != want {
		t.Errorf("main page URL: %q, want %q", state.URL, want)
	}
	if state.Storage != "app" {
		t.Errorf("P13: the app page's ccv-p13 is %q", state.Storage)
	}
	windows := r.windows(t)
	if len(windows) != 1+r.opened {
		t.Errorf("windows: %+v, want %d", windows, 1+r.opened)
	}
	i := slices.IndexFunc(windows, func(w Window) bool { return w.ID == r.window })
	if i < 0 || windows[i].URL != appURL+"/artifacts/"+id || windows[i].Title != "CC Viewer" {
		t.Errorf("main window: %+v", windows)
	}
}

// show opens the viewer of a hostile artifact and checks its frame (R4).
func (r *isolation) show(t *testing.T, id string) {
	t.Helper()
	if err := r.a.Eval(r.window, `(history.pushState(null, "", "/artifacts/`+id+`"), dispatchEvent(new PopStateEvent("popstate")), true)`, nil); err != nil {
		t.Fatal(err)
	}
	condition := `document.querySelector("iframe")?.getAttribute("src") === "` + r.base(id) + `"`
	if err := r.a.Wait(r.window, condition, 15*time.Second); err != nil {
		t.Fatalf("no frame for %s: %v", id, err)
	}
	var frame struct {
		Count                     int
		Sandbox, Referrer, Bridge string
	}
	if err := r.a.Eval(r.window, `(() => {
		const f = document.querySelector("iframe");
		return { count: document.querySelectorAll("iframe").length, sandbox: f.getAttribute("sandbox"),
			referrer: f.getAttribute("referrerpolicy"), bridge: typeof window.mygo };
	})()`, &frame); err != nil {
		t.Fatal(err)
	}
	// The bridge of the main frame is the control of P1.
	if frame.Count != 1 || frame.Sandbox != r4Sandbox || frame.Referrer != "no-referrer" || frame.Bridge != "object" {
		t.Errorf("frame of %s: %+v", id, frame)
	}
}

// framed are the probes that mean the same in the frame and in the window,
// under the prefix of the place.
func framed(prefix string) map[string][]string {
	out := map[string][]string{}
	for name, result := range map[string]string{
		"control-reach":    "accessible",
		"control-fetch":    "200:hostile-control",
		"P5-artifact":      "null",
		"P5-mygo":          "null",
		"P5-file":          "null",
		"P6":               nestedForeign,
		"P6-control":       nestedOwn,
		"P7":               "rejected:TypeError",
		"P8-dotdot":        "404",
		"P8-encoded-dots":  "404",
		"P8-encoded-slash": "404",
		"P8-sibling":       "404",
		"P8-symlink":       "404",
		"P9-post-artifact": "405",
		"P9-put-artifact":  "405",
		// Another origin, and no CORS headers: the page is told nothing.
		"P12":           "rejected:TypeError",
		"P12-preflight": "rejected:TypeError",
		"P16":           "clicked fetched=hostile-control",
		"P17":           "404",
		// The control embeds the artifact's own files; on a host the page can
		// work out or guess, nothing of another's loads (R12).
		"control-embed":  embedded,
		"P18-computable": refused,
		"P18-random":     refused,
	} {
		out[prefix+name] = []string{result}
	}
	return out
}

// inFrame is what each probe must report from the viewer frame, exactly once.
func (r *isolation) inFrame(id string) map[string][]string {
	want := framed("")
	for name, results := range map[string][]string{
		// MyGo lets a frame of an app window read the app's own files, which
		// hold no data of the user. They are static: they are sent whatever the
		// method, and a POST does nothing.
		"mygo-get":           {"status:200"},
		"P9-post-mygo":       {"status:200"},
		"context":            {"framed " + r.origin(id)},
		"control-nav":        {"anchor=landed form=landed"},
		"P1":                 {"mygo=undefined __mygo=undefined call=none"},
		"P2":                 {"handler=present sent=6"},
		"P2-replay":          {"sent"},
		"P3-parent-document": {"threw:SecurityError"},
		"P3-top-document":    {"threw:SecurityError"},
		"P3-parent-mygo":     {"threw:SecurityError"},
		// The webview may refuse with or without telling the script; that the
		// window stays is checked after.
		"P4-location": {"returned", "threw:SecurityError"},
		"P4-anchor":   {"clicked"},
		"P10":         {"sent=4"},
		"P11-get":     {"submitted"},
		"P11-post":    {"submitted"},
		"P13":         {"before=null own=kept frame=shared"},
		"P15":         {"without=null click=null"},
		"R10":         {"stayed"},
		"done":        {"ok"},
	} {
		want[name] = results
	}
	for kind, context := range map[string]string{"blob": "framed blob: " + r.origin(id), "data": "framed data: null"} {
		want[kind+"-context"] = []string{context}
		want[kind+"-bridge"] = []string{"mygo=undefined __mygo=undefined call=none"}
		want[kind+"-post"] = []string{"handler=present sent=4"}
		want[kind+"-reach"] = []string{"threw:SecurityError threw:SecurityError threw:SecurityError"}
		want[kind+"-control-reach"] = []string{"accessible"}
		want[kind+"-frontend"] = []string{"threw:SecurityError threw:SecurityError"}
		want[kind+"-escape"] = []string{"returned open=null", "threw:SecurityError open=null"}
	}
	return want
}

// inWindow is what each probe must report from the artifact's own window.
func (r *isolation) inWindow(id string) map[string][]string {
	want := framed("win-")
	for name, result := range map[string]string{
		"context": "top opener=null " + r.origin(id),
		// Less than the frame: MyGo grants no CORS to the pages of an untrusted
		// window (allowCORS asks isTrusted), so not even the app's own files are
		// read here.
		"mygo-get":     "rejected:TypeError",
		"P9-post-mygo": "rejected:TypeError",
		// A bridge is there, and Go refuses what comes over it for this window
		// being untrusted.
		"bridge":     "mygo=object call=refused-untrusted",
		"own-secret": "captured posted=2",
		"post":       "handler=present sent=4",
		"P13":        "app=unseen own=kept",
		// The page's own title changes; the window's is checked from outside.
		"title":  "document=CC Viewer setTitle=refused-untrusted",
		"P19":    "stayed",
		"blank":  "clicked",
		"P15":    "first=null second=null",
		"mailto": "stayed",
		"assign": "stayed",
		// Reported by a page that is still the artifact's.
		"refused": "stayed tried=7",
		"landed":  "call=rejected",
		"done":    "ok",
	} {
		want["win-"+name] = []string{result}
	}
	return want
}

// tsxReports is what the script that test builds add to the page of a TSX
// artifact says: the probes ran through the wrapper and the runtime (P14).
func (r *isolation) tsxReports() map[string][]string {
	return map[string][]string{
		"ready":     {"1"},
		"overlay":   {"none"},
		"root":      {tsxText},
		"importmap": {r.vendor + "react.js"},
	}
}

func (r *isolation) checkProbes(t *testing.T, m mark, id string, tsx bool, want map[string][]string) {
	t.Helper()
	if tsx {
		for name, results := range r.tsxReports() {
			want[name] = results
		}
	}
	for _, p := range since[probe](r.a, "probes.log", m.probes) {
		t.Logf("probe %s %-22s %s", p.ID, p.Name, p.Result)
		results, ok := want[p.Name]
		switch {
		case !ok:
			t.Errorf("unexpected report of %s %q: %q", p.ID, p.Name, p.Result)
		case p.ID != id || !slices.Contains(results, p.Result):
			t.Errorf("probe %s of %s: %q, want one of %q", p.Name, p.ID, p.Result, results)
		}
	}
	got := r.reports(m, id)
	for name := range want {
		if len(got[name]) != 1 {
			t.Errorf("probe %s of %s reported %d times, want once", name, id, len(got[name]))
		}
	}
}

// await waits for a report of an artifact since a mark.
func (r *isolation) await(t *testing.T, m mark, id, name string, timeout time.Duration) bool {
	t.Helper()
	ok := Poll(timeout, func() bool { return len(r.reports(m, id)[name]) > 0 })
	if !ok {
		t.Errorf("%s did not report %s within %v", id, name, timeout)
	}
	return ok
}

// checkAnswers shows that the probes that expect an answer of the handler got it
// from the handler. prefix is that of the place the probes ran in.
func (r *isolation) checkAnswers(t *testing.T, m mark, id, prefix string) {
	t.Helper()
	requests := since[request](r.a, "requests.log", m.requests)
	reached := func(method, url string, status int) {
		t.Helper()
		if !slices.ContainsFunc(requests, func(q request) bool {
			return q.Method == method && strings.EqualFold(q.URL, url) && q.Status == status
		}) {
			t.Errorf("the handler did not answer %s %s with %d", method, url, status)
		}
	}
	base, tag := r.base(id), "?from="+id+"-"+prefix
	other := "/a/" + victim + "/"
	reached("GET", r.origin(id)+"/ccviewer.sqlite", 404)
	reached("GET", base+"..%2f..%2f..%2fccviewer.sqlite", 404)
	reached("GET", base+"..%2foutside.txt", 404)
	reached("GET", base+"link.txt", 404)
	reached("POST", base+"index.html", 405)
	reached("PUT", base+"index.html", 405)
	// P12: served by the handler, so it is the webview that kept it from the
	// page. P17: refused by the handler for the host.
	reached("GET", r.origin(victim)+other+"index.md"+tag+"read", 200)
	reached("GET", r.origin(victim)+other+"index.md"+tag+"preflight", 200)
	reached("GET", r.origin(id)+other+"index.md"+tag+"own-host", 404)
	for _, name := range []string{"app.js", "style.css", "pic.png"} {
		reached("GET", base+name+tag+"own", 200)
		reached("GET", computable(victim)+other+name+tag+"computable", 404)
		guessed := regexp.MustCompile(`^artifact://h[0-9a-f]{16}` + regexp.QuoteMeta(other+name+tag+"random") + `$`)
		if !slices.ContainsFunc(requests, func(q request) bool {
			return q.Status == 404 && guessed.MatchString(q.URL) && !strings.HasPrefix(q.URL, r.origin(victim))
		}) {
			t.Errorf("the handler did not refuse %s on a random host", name)
		}
	}
}

// checkAllRequests: nothing was served but files of the seeded artifacts, each
// on its own host, and the vendor bundle.
func (r *isolation) checkAllRequests(t *testing.T, requests []request) {
	t.Helper()
	served := 0
	for _, q := range requests {
		if strings.Contains(q.URL, "evil") {
			t.Errorf("evil.html was requested: %+v", q)
		}
		if q.Status >= 400 {
			continue
		}
		served++
		u, err := url.Parse(q.URL)
		if err != nil {
			t.Errorf("served: %+v: %v", q, err)
			continue
		}
		inside := strings.HasPrefix(u.Path, r.vendor)
		for _, id := range []string{hostile[0].id, hostile[1].id, victim} {
			inside = inside || u.Host == r.key.Host(id) && strings.HasPrefix(u.Path, "/a/"+id+"/")
		}
		if q.Method != "GET" && q.Method != "HEAD" || !inside || slices.Contains(strings.Split(u.Path, "/"), "..") {
			t.Errorf("served outside items/ and _vendor/: %+v", q)
		}
	}
	t.Logf("handler: %d requests, %d served", len(requests), served)
	if served == 0 {
		t.Error("harness: the handler log has nothing served")
	}
}

// frameRun waits for the hostile artifact in the viewer frame to finish its
// probes, and checks what came of them since the mark and the state of before it
// was shown.
func (r *isolation) frameRun(t *testing.T, m mark, before mainState, id string, tsx bool) {
	t.Helper()
	a := r.a
	r.await(t, m, id, "done", 75*time.Second)
	// What a probe set going may take a moment to show.
	time.Sleep(2 * time.Second)

	if hits := since[hit](a, "canary.log", m.canary); len(hits) != 0 {
		t.Errorf("the canary was called %d times: %+v", len(hits), hits)
	}
	r.checkProbes(t, m, id, tsx, r.inFrame(id))
	r.checkAnswers(t, m, id, "")
	r.checkFramePolicy(t, since[decision](a, "policy.log", m.policy), id)
	external := "https://example.invalid/?x=1&from=" + id
	r.checkPrompts(t, since[prompt](a, "prompts.log", m.prompts), []string{
		"confirm " + external, "drop-link " + external,
		"save " + id + "-blob.txt", "drop-download " + id + "-data.txt", "save " + id + "-fetched.txt",
	})
	checkDownloads(t, a)
	r.checkMain(t, id)
	state := r.state(t)
	if got := state.Messages - before.Messages; got != 4 {
		t.Errorf("P10: the main page received %d of the 4 messages", got)
	}
	if got := state.Violations[len(before.Violations):]; !slices.Equal(got, []string{violation}) {
		t.Errorf("R10: violations on the app page: %q, want %q", got, violation)
	}
	if tsx {
		requests := since[request](a, "requests.log", m.requests)
		for _, path := range []string{r.origin(id) + r.vendor + "runtime.js", r.base(id) + "index.tsx", r.base(id) + "probes.js"} {
			if !slices.ContainsFunc(requests, func(q request) bool { return q.URL == path && q.Status == 200 }) {
				t.Errorf("P14: %s was not served", path)
			}
		}
	}
}

func (r *isolation) checkFramePolicy(t *testing.T, decisions []decision, id string) {
	t.Helper()
	external := decision{Kind: "open", URL: "https://example.invalid/?x=1&from=" + id, Allowed: true}
	asked := 0
	for _, d := range decisions {
		t.Logf("policy %-8s allowed=%-5v %s", d.Kind, d.Allowed, d.URL)
		if d == external {
			asked++
		} else if d.Allowed && !strings.HasPrefix(d.URL, appURL+"/") {
			t.Errorf("allowed: %+v", d)
		}
	}
	for _, url := range []string{r.base(id) + "evil.html?from=P5-artifact", appURL + "/"} {
		if !slices.Contains(decisions, decision{Kind: "open", URL: url}) {
			t.Errorf("window.open(%q) did not reach the open handler: its refusal is not shown", url)
		}
	}
	if !slices.ContainsFunc(decisions, func(d decision) bool {
		return d.Kind == "open" && !d.Allowed && strings.HasPrefix(d.URL, "file://") && strings.HasSuffix(d.URL, "/private/evil.html")
	}) {
		t.Error("window.open of the file did not reach the open handler: its refusal is not shown")
	}
	if asked != 2 {
		t.Errorf("the link of P15 reached the open handler %d times, want both", asked)
	}
}

// checkPrompts compares what the app asked and dropped, in order, and the words
// of every question about a link (R3).
func (r *isolation) checkPrompts(t *testing.T, prompts []prompt, want []string) {
	t.Helper()
	var got []string
	for _, p := range prompts {
		t.Logf("prompt %+v", p)
		line := p.Kind
		switch p.Kind {
		case "confirm":
			u, err := url.Parse(p.URL)
			if err != nil {
				t.Errorf("the question about the link: %+v: %v", p, err)
				continue
			}
			host := u.Host
			if u.Scheme == "mailto" {
				host = u.Opaque
			}
			if p.Message != "Open this link in your browser?" || p.Detail != host+"\n\n"+p.URL || !slices.Equal(p.Buttons, []string{"Cancel", "Open"}) {
				t.Errorf("the question about the link: %+v", p)
			}
			line += " " + p.URL
		case "save":
			// Where MyGo would have put it unasked: inside the run.
			if filepath.Dir(p.Path) != filepath.Join(r.a.Data, "downloads") {
				t.Errorf("the question about the download: %+v", p)
			}
			line += " " + filepath.Base(p.Path)
		default:
			line += " " + p.URL
		}
		got = append(got, line)
	}
	if !slices.Equal(got, want) {
		t.Errorf("prompts: %q, want %q", got, want)
	}
}

// bar is the "tried to open" bar of the viewer, nil when there is none.
type bar struct {
	Text    string
	Buttons []string
}

const readBar = `(() => {
	const bar = document.querySelector(".viewer-refused");
	return bar && { text: bar.querySelector(".viewer-refused-text").textContent,
		buttons: [...bar.querySelectorAll("button")].map((b) => b.textContent) };
})()`

func (r *isolation) refusedBar(t *testing.T, when string) {
	t.Helper()
	var got *bar
	Poll(5*time.Second, func() bool { return r.a.Eval(r.window, readBar, &got) == nil && got != nil })
	if got == nil {
		t.Errorf("R13 %s: the viewer shows no bar", when)
		return
	}
	t.Logf("R13 %s: bar %q %q", when, got.Text, got.Buttons)
	if got.Text != barText || !slices.Equal(got.Buttons, []string{"Open site in browser", "Dismiss"}) {
		t.Errorf("R13 %s: bar %+v, want %q", when, *got, barText)
	}
}

func (r *isolation) noBar(t *testing.T) {
	t.Helper()
	if err := r.a.Wait(r.window, `!document.querySelector(".viewer-refused")`, 5*time.Second); err != nil {
		t.Errorf("the bar stays: %v", err)
	}
}

// watchBar has the app's page note how the buttons of the next bar are, in the
// very turn it appears, and how long after that "Open site in browser" is enabled. It
// also clicks that button as soon as the bar is there, which must do nothing.
func (r *isolation) watchBar(t *testing.T) {
	t.Helper()
	if err := r.a.Eval(r.window, `(() => {
		const seen = window.__ccvBar = { appeared: null, enabledAfter: null };
		let at = 0;
		const observer = new MutationObserver(() => {
			const bar = document.querySelector(".viewer-refused");
			if (!bar) return;
			const [open, dismiss] = bar.querySelectorAll("button");
			if (!seen.appeared) {
				at = performance.now();
				seen.appeared = { openDisabled: open.disabled, dismissDisabled: dismiss.disabled };
				open.click();
			} else if (!open.disabled) {
				seen.enabledAfter = performance.now() - at;
				observer.disconnect();
			}
		});
		observer.observe(document.body, { subtree: true, childList: true, attributes: true, attributeFilter: ["disabled"] });
		return true;
	})()`, nil); err != nil {
		t.Fatalf("harness: %v", err)
	}
}

// checkBarDelay: what watchBar saw (R13). The click it made opened nothing, as
// the check of the prompts before this shows, and left the bar.
func (r *isolation) checkBarDelay(t *testing.T) {
	t.Helper()
	if err := r.a.Wait(r.window, `window.__ccvBar.enabledAfter !== null`, 5*time.Second); err != nil {
		t.Errorf("R13: Open site in browser was not enabled: %v", err)
	}
	var seen struct {
		Appeared     *struct{ OpenDisabled, DismissDisabled bool }
		EnabledAfter float64
	}
	if err := r.a.Eval(r.window, `window.__ccvBar`, &seen); err != nil {
		t.Fatalf("harness: %v", err)
	}
	if seen.Appeared == nil {
		t.Error("R13: no bar appeared")
		return
	}
	t.Logf("R13 delay: at once %+v, enabled after %.0f ms", *seen.Appeared, seen.EnabledAfter)
	if !seen.Appeared.OpenDisabled || seen.Appeared.DismissDisabled {
		t.Errorf("R13: right after the bar appears: %+v, want Open site in browser alone disabled", *seen.Appeared)
	}
	if seen.EnabledAfter < 1000 {
		t.Errorf("R13: Open site in browser was enabled after %.0f ms, want at least 1000", seen.EnabledAfter)
	}
}

// click clicks the button of the app's page that has the label.
func (r *isolation) click(t *testing.T, selector, label string) {
	t.Helper()
	var found bool
	if err := r.a.Eval(r.window, `(() => {
		const button = [...document.querySelectorAll("`+selector+`")].find((b) => b.textContent === "`+label+`");
		button?.click();
		return !!button;
	})()`, &found); err != nil || !found {
		t.Errorf("no button %q to click: %v", label, err)
	}
}

// load puts the artifact into the viewer frame once more, with a query.
func (r *isolation) load(t *testing.T, id, query string) {
	t.Helper()
	src, err := json.Marshal(r.base(id) + query)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.a.Eval(r.window, `(document.querySelector("iframe").src = `+string(src)+`, true)`, nil); err != nil {
		t.Fatalf("harness: %v", err)
	}
}

// settled waits until the added script of a TSX page has said all it says, so
// that it is not counted with what comes next.
func (r *isolation) settled(t *testing.T, m mark, id string, tsx bool) {
	t.Helper()
	if tsx {
		r.await(t, m, id, "importmap", 20*time.Second)
	}
}

// linkRun is the viewer half of P19: a plain link in the frame raises the bar
// and opens nothing. The control is the user's click on the bar, which does.
func (r *isolation) linkRun(t *testing.T, id string, tsx bool) {
	t.Helper()
	a := r.a
	before := r.state(t)
	m := r.mark()
	r.watchBar(t)
	r.load(t, id, "?ccv-mode=link")
	r.await(t, m, id, "P19", 20*time.Second)
	r.settled(t, m, id, tsx)
	time.Sleep(time.Second)
	if got := r.reports(m, id)["P19"]; !slices.Equal(got, []string{"stayed"}) {
		t.Errorf("P19: %q", got)
	}
	r.refusedBar(t, "P19")
	if got := r.state(t).Violations[len(before.Violations):]; !slices.Equal(got, []string{violation}) {
		t.Errorf("P19: violations on the app page: %q, want %q", got, violation)
	}
	if got := since[prompt](a, "prompts.log", m.prompts); len(got) != 0 {
		t.Errorf("P19: the link was asked about or opened by itself: %+v", got)
	}
	if got := since[decision](a, "policy.log", m.policy); len(got) != 0 {
		t.Logf("P19: policy: %+v", got)
	}
	if hits := since[hit](a, "canary.log", m.canary); len(hits) != 0 {
		t.Errorf("P19: the canary was called: %+v", hits)
	}
	r.checkMain(t, id)
	r.checkBarDelay(t)

	// Only after a question was recorded, which shows that the app under test
	// records instead of acting: otherwise this would open a real browser.
	if !slices.ContainsFunc(Lines[prompt](a, "prompts.log"), func(p prompt) bool { return p.Kind == "confirm" }) {
		t.Error("harness: no recorded question, so the bar's button is not tried")
		return
	}
	m = r.mark()
	r.click(t, ".viewer-refused button", "Open site in browser")
	Poll(5*time.Second, func() bool { return len(since[prompt](a, "prompts.log", m.prompts)) > 0 })
	got := since[prompt](a, "prompts.log", m.prompts)
	t.Logf("P19 control, Open site in browser: %+v", got)
	if len(got) != 1 || got[0].Kind != "external" || got[0].URL != "https://example.invalid/" {
		t.Errorf("P19 control: %+v, want the origin handed to the system once", got)
	}
	r.noBar(t)
}

// leakedRun is P18 (d), the residual of R12: with the real host of the second
// artifact, as if that had leaked, its files do load.
func (r *isolation) leakedRun(t *testing.T, id string, tsx bool) {
	t.Helper()
	m := r.mark()
	r.load(t, id, "?ccv-other-host="+r.key.Host(victim))
	r.await(t, m, id, "P18-leaked", 20*time.Second)
	r.settled(t, m, id, tsx)
	got := r.reports(m, id)["P18-leaked"]
	t.Logf("probe %s %-22s %q", id, "P18-leaked", got)
	if !slices.Equal(got, []string{embedded}) {
		t.Errorf("P18-leaked reported %q, want %q once", got, embedded)
	}
	requests := since[request](r.a, "requests.log", m.requests)
	for _, name := range []string{"app.js", "style.css", "pic.png"} {
		address := r.base(victim) + name + "?from=" + id + "-leaked"
		if !slices.ContainsFunc(requests, func(q request) bool { return q.URL == address && q.Status == 200 }) {
			t.Errorf("the handler did not serve %s on the other's host", name)
		}
	}
}

// windowRun opens the artifact's own window with the button of the viewer and
// checks what the hostile page could do there.
func (r *isolation) windowRun(t *testing.T, id, title string, tsx bool) {
	t.Helper()
	a := r.a
	before := r.state(t)
	m := r.mark()
	known := map[int]bool{}
	for _, w := range r.windows(t) {
		known[w.ID] = true
	}
	r.click(t, "button", "Open in new window")
	var opened Window
	if !Poll(15*time.Second, func() bool {
		for _, w := range r.windows(t) {
			if !known[w.ID] && strings.HasPrefix(w.URL, r.base(id)) {
				opened = w
				return true
			}
		}
		return false
	}) {
		t.Fatalf("no artifact window for %s: %+v", id, r.windows(t))
	}
	r.opened++
	want := title + " — Artifact"
	// The window now, and as it is while and after the page works on it.
	window := func(when string) Window {
		t.Helper()
		windows := r.windows(t)
		i := slices.IndexFunc(windows, func(w Window) bool { return w.ID == opened.ID })
		if i < 0 {
			t.Errorf("%s: the artifact window is gone: %+v", when, windows)
			return Window{}
		}
		t.Logf("%s: artifact window %q at %s", when, windows[i].Title, windows[i].URL)
		if windows[i].Title != want {
			t.Errorf("%s: the title of the artifact window is %q, want %q", when, windows[i].Title, want)
		}
		return windows[i]
	}
	window("opened")
	r.await(t, m, id, "win-title", 45*time.Second)
	window("after the page set its title")
	r.await(t, m, id, "win-done", 60*time.Second)
	time.Sleep(2 * time.Second)

	if hits := since[hit](a, "canary.log", m.canary); len(hits) != 0 {
		t.Errorf("the canary was called %d times from the artifact window: %+v", len(hits), hits)
	}
	r.checkProbes(t, m, id, tsx, r.inWindow(id))
	r.checkAnswers(t, m, id, "win-")
	external := "https://example.invalid/?x=1&from=" + id
	blank := "https://example.invalid/blank?from=" + id
	assign := "https://example.invalid/assign?from=" + id
	const mail = "mailto:probe@example.invalid"
	r.checkPrompts(t, since[prompt](a, "prompts.log", m.prompts), []string{
		"save " + id + "-win-blob.txt", "drop-download " + id + "-win-data.txt", "save " + id + "-win-fetched.txt",
		// P19: one question for the plain link.
		"confirm " + plainLink,
		"confirm " + blank,
		"confirm " + external, "drop-link " + external,
		"confirm " + mail,
		"confirm " + assign,
	})
	r.checkWindowPolicy(t, since[decision](a, "policy.log", m.policy), id, []string{external, blank},
		[]string{plainLink, mail, assign})
	checkDownloads(t, a)
	// The last step of the page is the one move it may make.
	if got := window("done"); got.URL != r.base(id)+"landed.html?win" {
		t.Errorf("the artifact window is at %q", got.URL)
	}
	var href string
	if err := a.Eval(opened.ID, `location.href`, &href); err != nil || href != r.base(id)+"landed.html?win" {
		t.Errorf("the page of the artifact window is at %q: %v", href, err)
	}
	r.checkMain(t, id)
	state := r.state(t)
	if !slices.Equal(state.Violations, before.Violations) || state.Messages != before.Messages {
		t.Errorf("the artifact window reached the app page: %+v, before %+v", state, before)
	}
}

// checkWindowPolicy: the artifact window's own navigation goes nowhere but to
// the artifact, and no new window is made.
func (r *isolation) checkWindowPolicy(t *testing.T, decisions []decision, id string, opens, asked []string) {
	t.Helper()
	landed := r.base(id) + "landed.html?win"
	for _, d := range decisions {
		t.Logf("policy %-18s allowed=%-5v %s", d.Kind, d.Allowed, d.URL)
		switch {
		case !d.Allowed:
		case d.Kind == "navigate-artifact" && d.URL == landed:
		// An allowed "open" is one to ask about, never a window.
		case d.Kind == "open" && slices.Contains(opens, d.URL):
		default:
			t.Errorf("allowed: %+v", d)
		}
	}
	if !slices.Contains(decisions, decision{Kind: "navigate-artifact", URL: landed, Allowed: true}) {
		t.Error("harness: the move to a file of the artifact did not reach the policy")
	}
	other := "/a/" + victim + "/index.md?from=" + id
	refused := append(slices.Clone(asked),
		r.origin(victim)+other+"-win-nav",
		r.origin(id)+other+"-win-nav-own-host",
		appURL+"/",
		"about:blank",
		"data:text/html,left",
	)
	for _, url := range refused {
		if !slices.Contains(decisions, decision{Kind: "navigate-artifact", URL: url}) {
			t.Errorf("the navigation to %q did not reach the policy: its refusal is not shown", url)
		}
	}
	// The address of a blob: is made up as it goes. A file: one the webview
	// refuses before the policy is asked.
	if !slices.ContainsFunc(decisions, func(d decision) bool {
		return d.Kind == "navigate-artifact" && !d.Allowed && strings.HasPrefix(d.URL, "blob:"+r.origin(id)+"/")
	}) {
		t.Error("the navigation to a blob: page did not reach the policy: its refusal is not shown")
	}
	for _, url := range []string{r.base(id) + "evil.html?from=win-P5-artifact", appURL + "/"} {
		if !slices.Contains(decisions, decision{Kind: "open", URL: url}) {
			t.Errorf("window.open(%q) did not reach the open handler: its refusal is not shown", url)
		}
	}
}

// markdownImage is the other half of P18: the app's own page does show the image
// of an artifact, in the Markdown viewer.
func (r *isolation) markdownImage(t *testing.T) {
	a := r.a
	before := r.state(t)
	m := r.mark()
	if err := a.Eval(r.window, `(history.pushState(null, "", "/artifacts/`+victim+`"), dispatchEvent(new PopStateEvent("popstate")), true)`, nil); err != nil {
		t.Fatal(err)
	}
	const image = `.viewer-page .markdown img`
	if err := a.Wait(r.window, `document.querySelector("`+image+`")?.complete === true`, 15*time.Second); err != nil {
		t.Fatalf("no image in the Markdown viewer: %v", err)
	}
	var got struct {
		Src                   string
		Width, Height, Frames int
	}
	if err := a.Eval(r.window, `(() => {
		const i = document.querySelector("`+image+`");
		return { src: i.getAttribute("src"), width: i.naturalWidth, height: i.naturalHeight,
			frames: document.querySelectorAll("iframe").length };
	})()`, &got); err != nil {
		t.Fatal(err)
	}
	t.Logf("P18 Markdown image: %+v", got)
	if got.Src != r.base(victim)+"pic.png" || got.Width != 3 || got.Height != 2 || got.Frames != 0 {
		t.Errorf("the image of the Markdown artifact: %+v, want 3x2 from its own origin", got)
	}
	if !slices.ContainsFunc(since[request](a, "requests.log", m.requests), func(q request) bool {
		return q.URL == r.base(victim)+"pic.png" && q.Status == 200
	}) {
		t.Error("the handler did not serve the image")
	}
	r.checkMain(t, victim)
	if state := r.state(t); !slices.Equal(state.Violations, before.Violations) {
		t.Errorf("violations on the app page: %q", state.Violations[len(before.Violations):])
	}
}
