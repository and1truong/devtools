package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"devtools/core/artifacts"
)

// openRig is a server whose OpenArtifact is a recorder.
func openRig(t *testing.T, fn OpenArtifactFunc) *rig {
	t.Helper()
	g := newRig(t)
	g.s.cfg.OpenArtifact = fn
	return g
}

func TestOpenArtifactRedirects(t *testing.T) {
	var gotID, gotFile string
	g := openRig(t, func(_ context.Context, id, file string) (string, error) {
		gotID, gotFile = id, file
		return "http://h0123456789abcdef.localhost:8123/a/" + id + "/" + url.PathEscape(file), nil
	})
	for _, c := range []struct {
		target, id, file, location string
	}{
		{"/open/artifact/spike", "spike", "", "http://h0123456789abcdef.localhost:8123/a/spike/"},
		{"/open/artifact/spike?file=index.html", "spike", "index.html", "http://h0123456789abcdef.localhost:8123/a/spike/index.html"},
		{"/open/artifact/spike?file=docs%2Fa%20b.html", "spike", "docs/a b.html", "http://h0123456789abcdef.localhost:8123/a/spike/docs%2Fa%20b.html"},
		{"/open/artifact/spike?file=", "spike", "", "http://h0123456789abcdef.localhost:8123/a/spike/"},
	} {
		for _, site := range []string{"", "same-origin", "none"} {
			w := g.do(req{target: c.target, signIn: true, header: map[string]string{"Sec-Fetch-Site": site}})
			if w.Code != http.StatusSeeOther || w.Header().Get("Location") != c.location {
				t.Errorf("%s (%q): %d %q", c.target, site, w.Code, w.Header().Get("Location"))
			}
			if gotID != c.id || gotFile != c.file {
				t.Errorf("%s: asked for %q %q", c.target, gotID, gotFile)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Errorf("%s: Cache-Control %q", c.target, w.Header().Get("Cache-Control"))
			}
		}
	}
	// HEAD is a GET.
	if w := g.do(req{method: http.MethodHead, target: "/open/artifact/spike", signIn: true}); w.Code != http.StatusSeeOther {
		t.Errorf("HEAD: %d", w.Code)
	}
}

// WR3, WR4, WR16: signed in, from the app or typed, a GET and nothing else.
func TestOpenArtifactGuards(t *testing.T) {
	calls := 0
	g := openRig(t, func(context.Context, string, string) (string, error) {
		calls++
		return "http://h0123456789abcdef.localhost:8123/a/x/", nil
	})
	for _, c := range []struct {
		r    req
		want int
	}{
		{req{target: "/open/artifact/x"}, 401},
		{req{target: "/open/artifact/x", signIn: true, header: map[string]string{"Sec-Fetch-Site": "cross-site"}}, 403},
		{req{target: "/open/artifact/x", signIn: true, header: map[string]string{"Sec-Fetch-Site": "same-site"}}, 403},
		{req{method: http.MethodPost, target: "/open/artifact/x", signIn: true, header: map[string]string{"Origin": "http://" + appHost}}, 405},
		{req{method: http.MethodPut, target: "/open/artifact/x", signIn: true}, 405},
		{req{method: http.MethodOptions, target: "/open/artifact/x"}, 405},
	} {
		if w := g.do(c.r); w.Code != c.want {
			t.Errorf("%s %s %v: %d, want %d", c.r.method, c.r.target, c.r.header, w.Code, c.want)
		}
	}
	if calls != 0 {
		t.Errorf("the lookup ran %d times for a refused request", calls)
	}
}

func TestOpenArtifactBadTargets(t *testing.T) {
	calls := 0
	g := openRig(t, func(context.Context, string, string) (string, error) {
		calls++
		return "", nil
	})
	for _, target := range []string{
		"/open", "/open/", "/open/artifact", "/open/artifact/", "/open/artifact/a/b", "/open/other/x",
		"/open/artifact/x?file=a&file=b", "/open/artifact/x?other=1", "/open/artifact/x?file=a&other=1",
	} {
		w := g.do(req{target: target, signIn: true})
		if w.Code != 404 && w.Code != 400 {
			t.Errorf("%s: %d", target, w.Code)
		}
		if w.Header().Get("Location") != "" {
			t.Errorf("%s: redirected", target)
		}
	}
	if calls != 0 {
		t.Errorf("the lookup ran %d times", calls)
	}
}

// A failure is shown in the tab that was opened.
func TestOpenArtifactErrorsShowInTheTab(t *testing.T) {
	for _, c := range []struct {
		err    error
		status int
		text   string
	}{
		{artifacts.ErrBadID, 400, "bad id"},
		{artifacts.ErrBadPath, 400, "bad path"},
		{artifacts.ErrNotFound, 404, "artifact not found"},
		{errors.New("disk on fire /Users/x"), 500, "internal error"},
	} {
		g := openRig(t, func(context.Context, string, string) (string, error) { return "", c.err })
		w := g.do(req{target: "/open/artifact/x", signIn: true})
		if w.Code != c.status || !contains(bodyOf(w), c.text) {
			t.Errorf("%v: %d %q", c.err, w.Code, bodyOf(w))
		}
		if contains(bodyOf(w), "disk on fire") {
			t.Errorf("the internal text leaked: %q", bodyOf(w))
		}
		if w.Header().Get("Location") != "" || w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%v: %v", c.err, w.Header())
		}
	}
}

func TestOpenArtifactWithoutALookup(t *testing.T) {
	g := newRig(t)
	if w := g.do(req{target: "/open/artifact/x", signIn: true}); w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
}
