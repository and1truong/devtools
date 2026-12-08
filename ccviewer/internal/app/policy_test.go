package app

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestPolicyNavigation(t *testing.T) {
	allowed := []string{
		"mygo://localhost",
		"mygo://localhost/",
		"mygo://localhost/s/-Users-a-b%2Fid",
		"mygo://localhost/artifacts?q=x&tag=a.b",
		"mygo://localhost/artifacts/spike#h-intro",
		"MYGO://localhost/",
	}
	denied := []string{
		"",
		"/artifacts",
		"mygo:/localhost/",
		"mygo:localhost",
		"mygo://files/",
		"mygo://localhost.example.com/",
		"mygo://localhost:80/",
		"mygo://user@localhost/",
		"artifact://files/a/x/",
		"artifact://localhost/",
		"file:///etc/hosts",
		"about:blank",
		"about:srcdoc",
		"data:text/html,<script>1</script>",
		"javascript:alert(1)",
		"blob:mygo://localhost/0000",
		"http://localhost/",
		"https://example.com/",
		"http://files.artifact.localhost/a/x/",
		"ftp://localhost/",
		"mygo://localhost\\@example.com/",
		"%zz",
	}
	for _, goos := range []string{"darwin", "windows", "linux"} {
		for _, u := range allowed {
			if !AllowNavigation(goos, u) {
				t.Errorf("%s: %q was denied", goos, u)
			}
		}
		for _, u := range denied {
			if AllowNavigation(goos, u) {
				t.Errorf("%s: %q was allowed", goos, u)
			}
		}
	}
	// The Windows form of the frontend is that of Windows only.
	for goos, want := range map[string]bool{"windows": true, "darwin": false, "linux": false} {
		if got := AllowNavigation(goos, "http://mygo.localhost/s/x"); got != want {
			t.Errorf("%s: http://mygo.localhost allowed = %v", goos, got)
		}
	}
}

func TestPolicyWindowGuards(t *testing.T) {
	guard := guardNavigation("darwin")
	for url, prevented := range map[string]bool{
		"mygo://localhost/artifacts": false,
		"artifact://files/a/x/":      true,
		"https://example.com/":       true,
	} {
		e := &mygo.NavigateEvent{URL: url}
		guard(e)
		if e.DefaultPrevented() != prevented {
			t.Errorf("%q prevented = %v", url, e.DefaultPrevented())
		}
	}
}

// fakePrompter answers as told and notes what it was asked, so that no test
// shows a dialog or opens the browser.
type fakePrompter struct {
	open bool   // the answer to a link
	save string // the answer to a download; "" cancels
	// asking, when set, receives each question about a link, which then waits
	// for answer.
	asking chan mygo.MessageOptions
	answer chan bool
	// during runs while a question about a download is open.
	during func()

	mu    sync.Mutex
	notes []string
}

func (p *fakePrompter) note(s string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.notes = append(p.notes, s)
}

func (p *fakePrompter) log() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.notes)
}

func (p *fakePrompter) confirmLink(_ *mygo.Window, url string, question mygo.MessageOptions) bool {
	p.note("confirm " + url)
	if p.asking != nil {
		p.asking <- question
		return <-p.answer
	}
	return p.open
}

func (p *fakePrompter) saveAs(_ *mygo.Window, defaultPath string) (string, bool) {
	p.note("save " + defaultPath)
	if p.during != nil {
		p.during()
	}
	return p.save, p.save != ""
}

func (p *fakePrompter) openExternal(url string) error {
	p.note("open " + url)
	return nil
}

// clockGate is a gate on a clock the test moves.
func clockGate() (g *gate, pass func(time.Duration)) {
	var mu sync.Mutex
	now := time.Now()
	g = newGate()
	g.now = func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	return g, func(d time.Duration) {
		mu.Lock()
		defer mu.Unlock()
		now = now.Add(d)
	}
}

// answered waits until the question under way has been dealt with.
func answered(t *testing.T, g *gate) {
	t.Helper()
	for range 1000 {
		g.mu.Lock()
		asking := g.asking
		g.mu.Unlock()
		if !asking {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the question was never answered")
}

func TestPolicyWindowOpen(t *testing.T) {
	external := []string{
		"http://example.com/a?b=1",
		"https://example.com",
		"HTTPS://example.com",
		"mailto:someone@example.com",
	}
	ignored := []string{
		"",
		"/artifacts",
		"//example.com",
		"http:",
		"http:example.com",
		"mailto:",
		"mygo://localhost/",
		"artifact://h798552d3924a30ba/a/x/evil.html",
		"file:///etc/hosts",
		"about:blank",
		"data:text/html,x",
		"javascript:alert(1)",
		"blob:https://example.com/0000",
		"tel:123",
		"x-apple.systempreferences:",
	}
	for _, open := range []bool{false, true} {
		for _, u := range append(slices.Clone(external), ignored...) {
			p := &fakePrompter{open: open}
			g := newGate()
			if options := openHandler(nil, p, g)(mygo.WindowOpenRequest{URL: u, UserInitiated: true}); options != nil {
				t.Errorf("%q got a window", u)
			}
			answered(t, g)
			var want []string
			if ExternalURL(u) {
				want = append(want, "confirm "+u)
				if open {
					want = append(want, "open "+u)
				}
			}
			// openExternal follows the gate: give it a moment.
			for range 100 {
				if len(p.log()) >= len(want) {
					break
				}
				time.Sleep(5 * time.Millisecond)
			}
			if got := p.log(); !slices.Equal(got, want) {
				t.Errorf("%q answered %v: %q, want %q", u, open, got, want)
			}
		}
	}
	for _, u := range external {
		if !ExternalURL(u) {
			t.Errorf("%q is not external", u)
		}
	}
	for _, u := range ignored {
		if ExternalURL(u) {
			t.Errorf("%q is external", u)
		}
	}
}

// One question at a time, and none for 3 seconds after a Cancel.
func TestPolicyLinkQuestionsAreLimited(t *testing.T) {
	p := &fakePrompter{asking: make(chan mygo.MessageOptions), answer: make(chan bool)}
	g, pass := clockGate()
	handler := openHandler(nil, p, g)
	ask := func(u string) {
		t.Helper()
		if handler(mygo.WindowOpenRequest{URL: u}) != nil {
			t.Errorf("%q got a window", u)
		}
	}
	asked := func() {
		t.Helper()
		select {
		case <-p.asking:
		case <-time.After(5 * time.Second):
			t.Fatal("no question")
		}
	}
	reply := func(open bool) {
		t.Helper()
		p.answer <- open
		answered(t, g)
	}
	const a, b = "https://example.invalid/a", "https://example.invalid/b"

	ask(a)
	asked()
	ask(b) // while the first question is open
	reply(false)
	ask(b) // right after the Cancel
	pass(cancelPause - time.Millisecond)
	ask(b)
	pass(time.Millisecond)
	ask(b)
	asked()
	reply(true)
	for range 1000 {
		if len(p.log()) == 3 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	ask(a) // no pause after Open
	asked()
	reply(false)

	want := []string{"confirm " + a, "confirm " + b, "open " + b, "confirm " + a}
	if got := p.log(); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestPolicyLinkQuestion(t *testing.T) {
	q := linkQuestion("https://trusted.example@evil.invalid:8443/path?q=1")
	if q.Message != "Open this link in your browser?" || q.Parent != nil {
		t.Errorf("%+v", q)
	}
	// Return and Escape cancel: MyGo takes the button labelled Cancel for
	// Escape when none is named.
	if !slices.Equal(q.Buttons, []string{"Cancel", "Open"}) || q.DefaultButton != 0 || q.CancelButton != 0 || q.Buttons[openButton] != "Open" {
		t.Errorf("buttons: %+v", q)
	}
	if want := "evil.invalid:8443\n\nhttps://trusted.example@evil.invalid:8443/path?q=1"; q.Detail != want {
		t.Errorf("%q", q.Detail)
	}
	if got := linkQuestion("mailto:a@example.invalid?subject=x").Detail; got != "a@example.invalid\n\nmailto:a@example.invalid?subject=x" {
		t.Errorf("%q", got)
	}
	// Nothing in an address can break the lines or reorder what is shown.
	got := linkQuestion("https://ex\u0430mple.invalid/\u202egpj.exe x").Detail
	if want := "ex%D0%B0mple.invalid\n\nhttps://ex%D0%B0mple.invalid/%E2%80%AEgpj.exe%20x"; got != want {
		t.Errorf("%q", got)
	}
	long := "https://example.invalid/" + strings.Repeat("a", 600)
	if got := linkQuestion(long).Detail; got != "example.invalid\n\n"+long[:maxShownURL]+"…" {
		t.Errorf("%q", got)
	}
	host := strings.Repeat("a.", 200) + "evil.invalid"
	first, _, _ := strings.Cut(linkQuestion("https://"+host+"/").Detail, "\n")
	if !strings.HasPrefix(first, "…") || !strings.HasSuffix(first, "evil.invalid") || len(first) != maxShownHost+len("…") {
		t.Errorf("%q", first)
	}
}

func TestPolicyDownload(t *testing.T) {
	event := func() *mygo.DownloadEvent {
		return &mygo.DownloadEvent{URL: "blob:x", SuggestedName: "a.txt", Path: "/downloads/a.txt"}
	}
	g, pass := clockGate()
	p := &fakePrompter{}
	handler := downloadHandler(nil, p, g)

	// Cancel, then nothing is asked for 3 seconds.
	e := event()
	handler(e)
	if !e.DefaultPrevented() {
		t.Error("a cancelled download goes on")
	}
	pass(cancelPause - time.Millisecond)
	e = event()
	handler(e)
	if !e.DefaultPrevented() {
		t.Error("a download right after a Cancel goes on")
	}
	pass(time.Millisecond)

	// Saved where the user says. One question at a time: a download arriving
	// while it is open is stopped.
	second := event()
	p.save = "/chosen/b.txt"
	p.during = func() { handler(second) }
	e = event()
	handler(e)
	if e.DefaultPrevented() || e.Path != "/chosen/b.txt" {
		t.Errorf("saved: %+v", e)
	}
	if !second.DefaultPrevented() {
		t.Error("a second download went on while the first was asked about")
	}

	// No pause after Save; a name without a folder when MyGo has none.
	p.during = nil
	e = &mygo.DownloadEvent{SuggestedName: "c.txt"}
	handler(e)
	if e.DefaultPrevented() || e.Path != "/chosen/b.txt" {
		t.Errorf("saved: %+v", e)
	}
	want := []string{"save /downloads/a.txt", "save /downloads/a.txt", "save c.txt"}
	if got := p.log(); !slices.Equal(got, want) {
		t.Errorf("%q, want %q", got, want)
	}
}

func TestPolicyRoute(t *testing.T) {
	for _, route := range []string{
		"/",
		"/?week=all&tag=a+b",
		"/s/-Users-a-my.app%2Fid",
		"/s/x/m/1b2c",
		"/artifacts/spike",
	} {
		if err := CheckRoute(route); err != nil {
			t.Errorf("%q: %v", route, err)
		}
	}
	for _, route := range []string{
		"",
		"s/x",
		"//example.com/",
		"///example.com/",
		"/\\example.com",
		"\\\\example.com",
		"/\t/example.com",
		"/a b",
		"/\n",
		"https://example.com/",
		"artifact://files/a/x/",
		"mygo://localhost/",
		"file:///etc/hosts",
		"javascript:alert(1)",
		"/%zz",
		"/" + strings.Repeat("a", maxRoute),
	} {
		if err := CheckRoute(route); err == nil {
			t.Errorf("%q was accepted", route)
		}
	}
	// Refused before any window is made: this test has no application.
	if err := NewWindows(false).Open("artifact://files/a/x/"); err == nil {
		t.Error("a window was opened on another scheme")
	}
}

func TestPolicyIsolatedStorage(t *testing.T) {
	if s := NewWindows(false).options().Page.Session; s != nil {
		t.Errorf("the app's own run uses session %+v, not the default one", s)
	}
	ws := NewWindows(true)
	s := ws.options().Page.Session
	if s == nil || !s.IsEphemeral() {
		t.Fatalf("session = %+v, want one that stays in memory", s)
	}
	if ws.options().Page.Session != s {
		t.Error("the windows of a run do not share their storage")
	}
	// The app's windows stay trusted and have no origins added to them.
	page := ws.options().Page
	if page.Untrusted || len(page.TrustedOrigins) != 0 {
		t.Errorf("page options = %+v", page)
	}
}
