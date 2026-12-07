package app

import (
	"strings"
	"testing"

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
		"artifact://files/a/x/evil.html",
		"file:///etc/hosts",
		"about:blank",
		"data:text/html,x",
		"javascript:alert(1)",
		"blob:https://example.com/0000",
		"tel:123",
		"x-apple.systempreferences:",
	}
	var opened []string
	handler := openHandler(func(u string) { opened = append(opened, u) })
	for _, u := range append(external, ignored...) {
		opened = nil
		if options := handler(mygo.WindowOpenRequest{URL: u}); options != nil {
			t.Errorf("%q got a window", u)
		}
		want := ExternalURL(u)
		if got := len(opened) == 1 && opened[0] == u; got != want || len(opened) > 1 {
			t.Errorf("%q: opened %v", u, opened)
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
