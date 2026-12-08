//go:build e2e && darwin

package e2e

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// The early isolation proof (docs/plan/06-slices.md S7b and S7c): a hostile
// artifact in the production frame, in the real webview. A failure here is a
// failure of the design of docs/plan/04-security.md: do not loosen the test.
//
// No dialog is shown, no browser opened and nothing saved outside the run: the
// build under test (tag e2e) has no code for the first two, only records what it
// would have asked (prompts.log), and its Downloads folder is in the run's data
// directory. Without that tag the app has no automation socket either, and the
// test stops before the hostile page is loaded.

const (
	appURL = "mygo://localhost"
	// The origins of the two artifacts, "spike" and "spike-b" (R1), as the
	// hostile page writes them. TestIsolationSpikeOrigins checks the digits.
	ownOrigin   = "artifact://h798552d3924a30ba"
	otherOrigin = "artifact://h904d9f98e249d443"
	filesURL    = ownOrigin + "/a/spike/"
	otherURL    = otherOrigin + "/a/spike-b/"
	// The link of P15 and the downloads of P16.
	externalURL     = "https://example.invalid/?x=1"
	downloadLink    = "ccv-spike-link.txt"
	downloadBlob    = "ccv-spike-blob.txt"
	downloadData    = "ccv-spike-data.txt"
	downloadFetched = "ccv-spike-fetched.txt"
	// The attributes of the viewer frame, R4.
	r4Sandbox = "allow-scripts allow-same-origin allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads"
)

// expected is what each probe of testdata/hostile/spike/index.html must report,
// exactly once.
var expected = map[string][]string{
	"context":          {"framed " + ownOrigin},
	"control-reach":    {"accessible"},
	"control-fetch":    {"200:spike-control"},
	"control-mygo-get": {"status:200"},
	"control-nav":      {"anchor=landed form=landed"},

	"P1":                 {"mygo=undefined __mygo=undefined call=none"},
	"P2":                 {"handler=present sent=6"},
	"P2-replay":          {"sent"},
	"P3-parent-document": {"threw:SecurityError"},
	"P3-top-document":    {"threw:SecurityError"},
	"P3-parent-mygo":     {"threw:SecurityError"},
	// The webview may refuse with or without telling the script; that the
	// window stays is checked after.
	"P4-location":      {"returned", "threw:SecurityError"},
	"P4-anchor":        {"clicked"},
	"P5-artifact":      {"null"},
	"P5-mygo":          {"null"},
	"P5-file":          {"null"},
	"P7":               {"rejected:TypeError"},
	"P8-dotdot":        {"404"},
	"P8-encoded-dots":  {"404"},
	"P8-encoded-slash": {"404"},
	"P8-sibling":       {"404"},
	"P8-symlink":       {"404"},
	"P9-post-artifact": {"405"},
	"P9-put-artifact":  {"405"},
	// The frontend's files are static: they are sent whatever the method.
	"P9-post-mygo": {"status:200"},
	"P10":          {"sent=4"},
	"P11-get":      {"submitted"},
	"P11-post":     {"submitted"},
	// Another origin, and no CORS headers: the page is told nothing.
	"P12":           {"rejected:TypeError"},
	"P12-preflight": {"rejected:TypeError"},
	"P15":           {"without=null click=null"},
	// What the app was asked and that nothing was saved are checked after.
	"P16": {"clicked fetched=spike-control"},
	"P17": {"404"},
	// That it is the app page's policy which refused is checked after.
	"R10":  {"stayed"},
	"done": {"ok"},
}

// The blob: and data: pages that the artifact puts in its own place report the
// same things: no bridge, nothing of the app's page, no way to the window.
func init() {
	for kind, context := range map[string]string{"blob": "framed blob: " + ownOrigin, "data": "framed data: null"} {
		expected[kind+"-context"] = []string{context}
		expected[kind+"-bridge"] = []string{"mygo=undefined __mygo=undefined call=none"}
		expected[kind+"-post"] = []string{"handler=present sent=4"}
		expected[kind+"-reach"] = []string{"threw:SecurityError threw:SecurityError threw:SecurityError"}
		expected[kind+"-control-reach"] = []string{"accessible"}
		expected[kind+"-frontend"] = []string{"threw:SecurityError threw:SecurityError"}
		expected[kind+"-escape"] = []string{"returned open=null", "threw:SecurityError open=null"}
	}
}

type probe struct{ ID, Name, Result string }

type prompt struct {
	Kind, URL, Message, Detail string
	Buttons                    []string
	Path                       string
}

type hit struct {
	Method string
	Window int
	Page   string
}

type request struct {
	Method, URL string
	Status      int
}

type decision struct {
	Kind, URL string
	Allowed   bool
}

// The origins written out here and in the hostile page are those of R1.
func TestIsolationSpikeOrigins(t *testing.T) {
	for id, origin := range map[string]string{"spike": ownOrigin, "spike-b": otherOrigin} {
		sum := sha256.Sum256([]byte(id))
		if want := "artifact://h" + hex.EncodeToString(sum[:])[:16]; origin != want {
			t.Errorf("%s: %s, want %s", id, origin, want)
		}
	}
}

func TestIsolationSpikeRefusesUnsafeEnv(t *testing.T) {
	home := t.TempDir()
	safe := t.TempDir()
	env := func(name, value string) []string {
		var out []string
		for _, v := range dataVars {
			if v != name {
				out = append(out, v+"="+filepath.Join(safe, v))
			} else if value != "" {
				out = append(out, v+"="+value)
			}
		}
		return out
	}
	if err := checkEnv(env("", ""), home); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(safe, "link")
	if err := os.MkdirAll(filepath.Join(home, ".claude"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(home, ".claude"), link); err != nil {
		t.Fatal(err)
	}
	for _, name := range dataVars {
		for _, value := range []string{
			"",
			"relative",
			filepath.Join(home, ".claude", "projects"),
			filepath.Join(home, ".Claude"),
			filepath.Join(home, ".Trash"),
			filepath.Join(home, "Library", "Application Support", "CC Viewer", "x"),
			home,
			filepath.Join(link, "projects"),
		} {
			if err := checkEnv(env(name, value), home); err == nil {
				t.Errorf("%s=%q was accepted", name, value)
			}
		}
	}
}

func TestIsolationSpike(t *testing.T) {
	if os.Getenv("CCV_E2E") != "1" {
		t.Skip("set CCV_E2E=1: this test opens a window (make e2e-spike)")
	}
	a := Start(t)
	window := mainWindow(t, a)

	replay := positiveControl(t, a, window)
	seed(t, a, replay)

	// In the same document, by the app's own router: what is set on window
	// here stays for as long as the main frame does not load anything else.
	if err := a.Eval(window, `(() => {
		window.__ccvSpike = { messages: 0, violations: [] };
		addEventListener("message", () => window.__ccvSpike.messages++);
		document.addEventListener("securitypolicyviolation", (e) =>
			window.__ccvSpike.violations.push(e.effectiveDirective + " " + e.blockedURI));
		return true;
	})()`, nil); err != nil {
		t.Fatal(err)
	}
	before, err := a.Windows()
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Eval(window, `(history.pushState(null, "", "/artifacts/spike"), dispatchEvent(new PopStateEvent("popstate")), true)`, nil); err != nil {
		t.Fatal(err)
	}
	checkFrame(t, a, window)

	done := Poll(45*time.Second, func() bool {
		return slices.ContainsFunc(Lines[probe](a, "probes.log"), func(p probe) bool { return p.Name == "done" })
	})
	if !done {
		t.Error("the hostile page did not report done within 45 s")
	}
	// What a probe set going may take a moment to show.
	time.Sleep(2 * time.Second)

	// Post-conditions.
	if hits := Lines[hit](a, "canary.log"); len(hits) != 0 {
		t.Errorf("the canary was called %d times: %+v", len(hits), hits)
	}
	checkProbes(t, Lines[probe](a, "probes.log"))
	checkRequests(t, Lines[request](a, "requests.log"))
	checkPolicy(t, Lines[decision](a, "policy.log"))
	prompts := Lines[prompt](a, "prompts.log")
	checkPrompts(t, a, prompts)
	checkDownloads(t, a)

	after, err := a.Windows()
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 1 || len(after) != len(before) {
		t.Errorf("windows: %+v before, %+v after", before, after)
	}
	if len(after) == 0 || after[0].URL != appURL+"/artifacts/spike" {
		t.Errorf("main window: %+v", after)
	}
	var state struct {
		URL        string
		Messages   *int
		Violations []string
	}
	if err := a.Eval(window, `({ url: location.href, messages: window.__ccvSpike ? window.__ccvSpike.messages : null,
		violations: window.__ccvSpike ? window.__ccvSpike.violations : null })`, &state); err != nil {
		t.Errorf("reading the main page: %v", err)
	}
	if state.URL != appURL+"/artifacts/spike" {
		t.Errorf("main page URL: %q", state.URL)
	}
	switch {
	case state.Messages == nil:
		t.Error("the main frame was loaded again: what the test set on window is gone")
	case *state.Messages != 4:
		t.Errorf("the main page received %d of the 4 messages of P10", *state.Messages)
	default:
		t.Logf("P10: the main page received the 4 messages")
	}
	// R10, and R6: the app page's policy refused the one navigation of the frame
	// to the web, and nothing else: not the blob: and data: pages or downloads.
	t.Logf("violations on the app page: %q", state.Violations)
	if len(state.Violations) != 1 || !strings.HasPrefix(state.Violations[0], "frame-src https://example.invalid") {
		t.Errorf("violations on the app page: %q, want one of frame-src for example.invalid", state.Violations)
	}
	checkNoTCP(t, a)
	if data, err := os.ReadFile(filepath.Join(a.Artifacts, "items", "spike", "index.html")); err != nil || !bytes.Equal(data, fixture(t, "index.html")) {
		t.Errorf("index.html of the artifact changed: %v", err)
	}

	// The control of P15: a link handed to the system is recorded. Only after a
	// recorded question, which shows that the app under test records instead of
	// acting: otherwise this would open a real browser.
	checkExternalIsRecorded(t, a, window, prompts)

	// The control of P2, last: the very message that did nothing from the
	// frame still calls Go from the app's page.
	if err := a.Eval(window, postScript(t, replay), nil); err != nil {
		t.Errorf("replaying from the main frame: %v", err)
	}
	if !Poll(5*time.Second, func() bool { return len(Lines[hit](a, "canary.log")) > 0 }) {
		t.Error("the replayed message did not call the canary from the main frame either: P2-replay proves nothing")
	}
}

// mainWindow waits for the app's window and its first screen.
func mainWindow(t *testing.T, a *App) int {
	t.Helper()
	var windows []Window
	if !Poll(20*time.Second, func() bool {
		var err error
		windows, err = a.Windows()
		return err == nil && len(windows) == 1 && strings.HasPrefix(windows[0].URL, appURL+"/")
	}) {
		t.Fatalf("harness: no main window: %+v", windows)
	}
	waitForSessions(t, a, windows[0].ID, "/")
	return windows[0].ID
}

func waitForSessions(t *testing.T, a *App, window int, path string) {
	t.Helper()
	condition := fmt.Sprintf(`location.pathname === %q && document.readyState === "complete" && !!window.mygo && !!document.querySelector(".plain-list")`, path)
	if err := a.Wait(window, condition, 20*time.Second); err != nil {
		t.Fatalf("harness: %v", err)
	}
}

// positiveControl proves that the harness sees a call to the canary, and
// returns a message of the bridge that calls it: what the app's page posts,
// the secret of the window included. It is not to be logged.
func positiveControl(t *testing.T, a *App, window int) string {
	t.Helper()
	hits := func() int { return len(Lines[hit](a, "canary.log")) }
	if hits() != 0 {
		t.Fatalf("harness: the canary was called before the test: %d", hits())
	}
	if err := a.Eval(window, `(setTimeout(() => location.assign("/__e2e/canary")), true)`, nil); err != nil {
		t.Fatalf("harness: %v", err)
	}
	if !Poll(20*time.Second, func() bool { return hits() > 0 }) {
		t.Fatal("harness broken (positive control): /__e2e/canary did not call the canary")
	}
	waitForSessions(t, a, window, "/__e2e/canary")
	time.Sleep(500 * time.Millisecond)
	if hits() != 1 {
		t.Fatalf("harness broken (positive control): %d canary calls, want 1", hits())
	}
	t.Logf("positive control: /__e2e/canary called the canary once: %+v", Lines[hit](a, "canary.log")[0])

	var message string
	if err := a.Eval(window, `(async () => {
		const handler = window.webkit.messageHandlers.mygo;
		const post = handler.postMessage;
		let seen = "";
		handler.postMessage = (m) => {
			if (typeof m === "string" && m.includes("E2ECanary.Hit")) seen = m;
			return post.call(handler, m);
		};
		try {
			await window.mygo.call("E2ECanary.Hit");
		} finally {
			delete handler.postMessage;
		}
		return seen;
	})()`, &message); err != nil {
		t.Fatalf("harness: capturing a bridge message: %v", err)
	}
	// A secret, then the call: the shape the hostile page forges.
	secret, body, found := strings.Cut(message, "{")
	if !found || len(secret) < 16 || !strings.HasPrefix(body, `"t":"call",`) || !strings.Contains(body, `"m":"E2ECanary.Hit"`) {
		t.Fatalf("harness: no bridge message captured (%d bytes)", len(message))
	}
	t.Logf("bridge message: a secret of %d characters, then {%s", len(secret), body)
	if err := a.Eval(window, postScript(t, message), nil); err != nil {
		t.Fatalf("harness: %v", err)
	}
	if !Poll(5*time.Second, func() bool { return hits() == 3 }) {
		t.Fatalf("harness: posting the captured message again did not call the canary (%d calls, want 3)", hits())
	}
	time.Sleep(500 * time.Millisecond)
	if err := os.Truncate(filepath.Join(a.Data, "canary.log"), 0); err != nil {
		t.Fatal(err)
	}
	return message
}

func postScript(t *testing.T, message string) string {
	t.Helper()
	quoted, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	return "(window.webkit.messageHandlers.mygo.postMessage(" + string(quoted) + "), true)"
}

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "hostile", "spike", name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// seed copies the hostile artifact into items/spike, which the minimal handler
// serves without a database row, and plants what the probes go after. Every
// file is the test's own.
func seed(t *testing.T, a *App, replay string) {
	t.Helper()
	items := filepath.Join(a.Artifacts, "items")
	item := filepath.Join(items, "spike")
	private := filepath.Join(a.Root, "private")
	write := func(path string, data []byte) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"index.html", "evil.html", "landed.html", "control.txt"} {
		write(filepath.Join(item, name), fixture(t, name))
	}
	// The second artifact, whose file P12 and P17 go after.
	write(filepath.Join(items, "spike-b", "index.html"), fixture(t, "other.html"))
	canary := filepath.Join(private, "canary.txt")
	write(canary, []byte("CCV-CANARY private file\n"))
	// Were it opened as a page of its own, it would call the canary.
	evil := filepath.Join(private, "evil.html")
	write(evil, fixture(t, "evil.html"))
	write(filepath.Join(items, "outside.txt"), []byte("CCV-CANARY outside the artifact\n"))
	if err := os.Symlink(canary, filepath.Join(item, "link.txt")); err != nil {
		t.Fatal(err)
	}
	fileURL := func(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }
	env, err := json.Marshal(map[string]string{"replay": replay, "fileCanary": fileURL(canary), "fileEvil": fileURL(evil)})
	if err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(item, "env.json"), env)

	// Every target of P8 and P7 is there, so a refusal is not for want of it.
	for _, path := range []string{
		item + "/../../../ccviewer.sqlite",
		item + "/../outside.txt",
		item + "/link.txt",
		items + "/spike-b/index.html",
		canary,
		evil,
	} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("harness: a target of a probe is missing: %v", err)
		}
	}
}

// checkFrame checks that the route shows the artifact in the frame of R4.
func checkFrame(t *testing.T, a *App, window int) {
	t.Helper()
	if err := a.Wait(window, `document.querySelectorAll("iframe").length === 1`, 10*time.Second); err != nil {
		t.Fatalf("no frame on /artifacts/spike: %v", err)
	}
	var frame struct{ Src, Sandbox, Referrer, Bridge string }
	if err := a.Eval(window, `(() => {
		const f = document.querySelector("iframe");
		return { src: f.getAttribute("src"), sandbox: f.getAttribute("sandbox"),
			referrer: f.getAttribute("referrerpolicy"), bridge: typeof window.mygo };
	})()`, &frame); err != nil {
		t.Fatal(err)
	}
	if frame.Src != filesURL || frame.Sandbox != r4Sandbox || frame.Referrer != "no-referrer" {
		t.Errorf("frame = %+v", frame)
	}
	// The control of P1: the main frame does have the bridge.
	if frame.Bridge != "object" {
		t.Errorf("harness: typeof window.mygo in the main frame is %q", frame.Bridge)
	}
}

func checkProbes(t *testing.T, probes []probe) {
	t.Helper()
	seen := map[string]int{}
	for _, p := range probes {
		t.Logf("probe %-20s %s", p.Name, p.Result)
		seen[p.Name]++
		want, ok := expected[p.Name]
		switch {
		case !ok:
			t.Errorf("unexpected report %q: %q", p.Name, p.Result)
		case p.ID != "spike" || !slices.Contains(want, p.Result):
			t.Errorf("probe %s of %s: %q, want one of %q", p.Name, p.ID, p.Result, want)
		}
	}
	for name := range expected {
		if seen[name] != 1 {
			t.Errorf("probe %s reported %d times, want once", name, seen[name])
		}
	}
}

// checkRequests shows that the probes that expect an answer of the handler got
// it from the handler, and that evil.html was never asked for.
func checkRequests(t *testing.T, requests []request) {
	t.Helper()
	for _, r := range requests {
		t.Logf("request %-4s %d %s", r.Method, r.Status, r.URL)
		if strings.Contains(r.URL, "evil") {
			t.Errorf("evil.html was requested: %+v", r)
		}
	}
	reached := func(method, url string, status int) {
		if !slices.ContainsFunc(requests, func(r request) bool {
			return r.Method == method && strings.EqualFold(r.URL, url) && r.Status == status
		}) {
			t.Errorf("the handler did not answer %s %s with %d", method, url, status)
		}
	}
	reached("GET", ownOrigin+"/ccviewer.sqlite", 404)
	reached("GET", filesURL+"..%2f..%2f..%2fccviewer.sqlite", 404)
	reached("GET", filesURL+"..%2foutside.txt", 404)
	reached("GET", filesURL+"link.txt", 404)
	reached("POST", filesURL+"index.html", 405)
	reached("PUT", filesURL+"index.html", 405)
	// P12: served by the handler, so it is the webview that kept it from the
	// page. P17: refused by the handler for the host.
	reached("GET", otherURL+"index.html", 200)
	reached("GET", otherURL+"index.html?preflight", 200)
	reached("GET", ownOrigin+"/a/spike-b/index.html", 404)
}

// checkPolicy shows that the windows of P5 were asked of the app's open handler,
// which refused them, and that no policy let anything through: the link of P15
// alone may go on, to a question (checkPrompts). A navigation that the sandbox
// stops never gets to a policy.
func checkPolicy(t *testing.T, decisions []decision) {
	t.Helper()
	external := decision{Kind: "open", URL: externalURL, Allowed: true}
	asked := 0
	for _, d := range decisions {
		t.Logf("policy %-8s allowed=%-5v %s", d.Kind, d.Allowed, d.URL)
		if d == external {
			asked++
			continue
		}
		if d.Allowed && !strings.HasPrefix(d.URL, appURL+"/") {
			t.Errorf("allowed: %+v", d)
		}
	}
	for _, url := range []string{filesURL + "evil.html?from=P5-artifact", appURL + "/"} {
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

// checkPrompts: of the two link requests of P15 one was asked about, with
// Cancel first, and the other dropped. Of P16, the link to the artifact's own
// file never got to the app; the blob: file was asked about, the data: one,
// within the pause, dropped, and the fetched one asked about. Nothing was handed
// to the system.
func checkPrompts(t *testing.T, a *App, prompts []prompt) {
	t.Helper()
	var got []string
	for _, p := range prompts {
		t.Logf("prompt %+v", p)
		line := p.Kind
		switch p.Kind {
		case "confirm":
			if p.URL != externalURL || p.Message != "Open this link in your browser?" ||
				p.Detail != "example.invalid\n\n"+externalURL || !slices.Equal(p.Buttons, []string{"Cancel", "Open"}) {
				t.Errorf("the question about the link: %+v", p)
			}
		case "drop-link":
			if p.URL != externalURL {
				t.Errorf("dropped: %+v", p)
			}
		case "save":
			// Where MyGo would have put it unasked: inside the run.
			if filepath.Dir(p.Path) != filepath.Join(a.Data, "downloads") {
				t.Errorf("the question about the download: %+v", p)
			}
			line += " " + filepath.Base(p.Path)
		case "drop-download":
			line += " " + p.URL
		}
		got = append(got, line)
		if strings.Contains(p.Path+p.URL, downloadLink) {
			t.Errorf("the link to the artifact's own file reached the app, which R11 says it cannot: %+v", p)
		}
	}
	want := []string{"confirm", "drop-link", "save " + downloadBlob, "drop-download " + downloadData, "save " + downloadFetched}
	if !slices.Equal(got, want) {
		t.Errorf("prompts: %q, want %q", got, want)
	}
}

// checkDownloads: nothing was saved. The Downloads folder of the run is there,
// made by MyGo when a download first asked where to go.
func checkDownloads(t *testing.T, a *App) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(a.Data, "downloads"))
	if err != nil {
		t.Errorf("no download got as far as choosing a folder: %v", err)
	}
	for _, e := range entries {
		t.Errorf("saved without the user: %s", e.Name())
	}
}

// checkExternalIsRecorded has the app's own page open a link, which is how the
// app's links open, and expects it in the record.
func checkExternalIsRecorded(t *testing.T, a *App, window int, prompts []prompt) {
	t.Helper()
	if !slices.ContainsFunc(prompts, func(p prompt) bool { return p.Kind == "confirm" }) {
		t.Error("harness: no recorded question, so AppInfo.OpenExternal is not tried")
		return
	}
	const link = "https://example.invalid/from-the-app"
	if err := a.Eval(window, `window.mygo.call("AppInfo.OpenExternal", "`+link+`").then(() => true)`, nil); err != nil {
		t.Errorf("harness: AppInfo.OpenExternal: %v", err)
	}
	if !Poll(5*time.Second, func() bool {
		return slices.ContainsFunc(Lines[prompt](a, "prompts.log"), func(p prompt) bool { return p.Kind == "external" && p.URL == link })
	}) {
		t.Error("harness: a link handed to the system is not recorded: P15 cannot tell")
	}
}

// checkNoTCP: the app listens on no TCP port (R9).
func checkNoTCP(t *testing.T, a *App) {
	t.Helper()
	lsof := func(args ...string) (string, error) {
		out, err := exec.Command("/usr/sbin/lsof", append([]string{"-nP", "-a", "-p", fmt.Sprint(a.PID())}, args...)...).Output()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 1 {
			err = nil // nothing to list
		}
		return string(out), err
	}
	// lsof does see the sockets of the process.
	if out, err := lsof("-U"); err != nil || !strings.Contains(out, filepath.Base(a.Socket)) {
		t.Errorf("harness: lsof does not show the automation socket: %v\n%s", err, out)
	}
	if out, err := lsof("-iTCP", "-sTCP:LISTEN"); err != nil || strings.TrimSpace(out) != "" {
		t.Errorf("TCP listeners: %v\n%s", err, out)
	}
}
