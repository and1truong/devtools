package server

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"devtools/core/artifactfs"
	"devtools/core/tsxvendor"

	"ccweb/internal/artifacthost"
	"ccweb/internal/rpc"
)

// A tiny PNG signature is enough for the content sniffing.
var pngBytes = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")

// artifactRig is a server whose artifact hosts serve two artifacts on disk.
type artifactRig struct {
	*rig
	key    artifactfs.OriginKey
	items  string
	vendor *tsxvendor.Bundle
}

func newArtifactRig(t *testing.T) *artifactRig {
	t.Helper()
	g := newRig(t)
	key, err := artifactfs.NewOriginKey(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := tsxvendor.Load(tsxvendor.Dist())
	if err != nil {
		t.Fatalf("the vendor bundle is not built (make vendor): %v", err)
	}
	items := filepath.Join(t.TempDir(), "items")
	write := func(name, content string) {
		full := filepath.Join(items, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("alpha/index.html", "<p>alpha</p>")
	write("alpha/app.js", "window.a=1")
	write("alpha/pic.png", string(pngBytes))
	write("alpha/sub/page.html", "<p>sub</p>")
	write("bravo/index.html", "<p>bravo</p>")
	// A TSX artifact (W7): its page is the wrapper, its entry is source text.
	write("tsx/index.tsx", "export default function App() { return <p>tsx</p>; }")
	write("tsx/lib/util.ts", "export const n = 1;")
	records := map[string]artifactfs.Record{
		"alpha": {Title: "Alpha", Entry: "index.html"},
		"bravo": {Title: "Bravo", Entry: "index.html"},
		"tsx":   {Title: tsxTitle, Entry: "index.tsx", TSX: true},
	}
	source := artifactfs.Source{
		Items: items, Vendor: bundle, Key: key,
		Find: func(_ context.Context, id string) (artifactfs.Record, bool, error) {
			r, ok := records[id]
			return r, ok, nil
		},
	}
	d := rpc.New()
	if err := d.Register(g.probe); err != nil {
		t.Fatal(err)
	}
	g.s = New(Config{
		Port: port, Secrets: g.secrets, RPC: d, Hub: g.hub,
		Dist:           fstest.MapFS{"index.html": {Data: []byte("<!doctype html>")}},
		ArtifactSource: func() (artifactfs.Source, bool) { return source, true },
	})
	return &artifactRig{rig: g, key: key, items: items, vendor: bundle}
}

// host is the Host header of the artifact.
func (a *artifactRig) host(id string) string { return artifacthost.Host(a.key.Host(id), port) }

func (a *artifactRig) get(id, target string, mod func(*req)) *httptest.ResponseRecorder {
	r := req{host: a.host(id), target: target}
	if mod != nil {
		mod(&r)
	}
	return a.do(r)
}

// WR7: what an artifact host serves, with the headers it carries.
func TestArtifactHostServesItsArtifact(t *testing.T) {
	a := newArtifactRig(t)
	for _, c := range []struct {
		target, ctype, body string
	}{
		{"/a/alpha/", "text/html; charset=utf-8", "<p>alpha</p>"},
		{"/a/alpha/index.html", "text/html; charset=utf-8", "<p>alpha</p>"},
		{"/a/alpha/app.js", "text/javascript; charset=utf-8", "window.a=1"},
		{"/a/alpha/sub/page.html", "text/html; charset=utf-8", "<p>sub</p>"},
		{"/a/alpha/sub%2fpage.html", "text/html; charset=utf-8", "<p>sub</p>"}, // still inside the artifact
	} {
		w := a.get("alpha", c.target, nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != c.ctype || bodyOf(w) != c.body {
			t.Errorf("%s: %d %q %q", c.target, w.Code, w.Header().Get("Content-Type"), bodyOf(w))
		}
		wantHeaders := map[string]string{
			"Content-Security-Policy":      "frame-ancestors 'self' http://127.0.0.1:8123",
			"Cross-Origin-Resource-Policy": "same-origin",
			"X-Content-Type-Options":       "nosniff",
			"Referrer-Policy":              "no-referrer",
		}
		for name, want := range wantHeaders {
			if got := w.Header().Get(name); got != want {
				t.Errorf("%s: %s = %q, want %q", c.target, name, got, want)
			}
		}
	}
	// An image is embeddable by the app's own page (R12): no CORP.
	if w := a.get("alpha", "/a/alpha/pic.png", nil); w.Code != 200 || w.Header().Get("Cross-Origin-Resource-Policy") != "" {
		t.Errorf("image: %d CORP %q", w.Code, w.Header().Get("Cross-Origin-Resource-Policy"))
	}
	// The frame-ancestors rule is on the errors too.
	if w := a.get("alpha", "/a/alpha/nope.html", nil); w.Code != 404 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors") {
		t.Errorf("404: %d %v", w.Code, w.Header())
	}
	// HEAD.
	if w := a.get("alpha", "/a/alpha/", func(r *req) { r.method = http.MethodHead }); w.Code != 200 || bodyOf(w) != "" {
		t.Errorf("HEAD: %d %q", w.Code, bodyOf(w))
	}
}

// R1: an artifact is served on its own host only; the vendor bundle on any.
func TestArtifactHostIsForItsOwnArtifactOnly(t *testing.T) {
	a := newArtifactRig(t)
	if w := a.get("bravo", "/a/alpha/", nil); w.Code != 404 {
		t.Errorf("alpha on bravo's host: %d", w.Code)
	}
	if w := a.get("alpha", "/a/bravo/", nil); w.Code != 404 {
		t.Errorf("bravo on alpha's host: %d", w.Code)
	}
	// A well-formed host that is nobody's.
	w := a.do(req{host: artifacthost.Host("h0000000000000000", port), target: "/a/alpha/"})
	if w.Code != 404 {
		t.Errorf("a stranger's host: %d", w.Code)
	}
	if w := a.get("alpha", "/a/nope/", nil); w.Code != 404 {
		t.Errorf("unknown id: %d", w.Code)
	}
	for _, id := range []string{"alpha", "bravo"} {
		w := a.get(id, "/_vendor/"+a.vendor.Hash+"/manifest.json", nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != "application/json" {
			t.Errorf("vendor on %s: %d %q", id, w.Code, w.Header().Get("Content-Type"))
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors") {
			t.Errorf("vendor on %s has no frame-ancestors", id)
		}
	}
	if w := a.get("alpha", "/_vendor/"+strings.Repeat("0", len(a.vendor.Hash))+"/manifest.json", nil); w.Code != 404 {
		t.Errorf("vendor, wrong hash: %d", w.Code)
	}
}

// ".." in every spelling stays inside the artifact, or is a 404.
func TestArtifactHostTraversal(t *testing.T) {
	a := newArtifactRig(t)
	for _, target := range []string{
		"/a/alpha/../bravo/index.html",
		"/a/alpha/%2e%2e/bravo/index.html",
		"/a/alpha/..%2fbravo/index.html",
		"/a/alpha/%2e%2e%2fbravo/index.html",
		"/a/alpha/sub/../../bravo/index.html",
		"/a/alpha/sub/%2e%2e/%2e%2e/bravo/index.html",
		"/a/alpha//app.js",
		"/a/alpha/./app.js",
		"/a/alpha/%00",
		"/a/alpha/..\\bravo\\index.html",
		"/a/../a/bravo/index.html",
	} {
		w := a.get("alpha", target, nil)
		if strings.Contains(bodyOf(w), "bravo") {
			t.Errorf("%s reached bravo: %d", target, w.Code)
		}
		if w.Code == 200 {
			// What is served is a file of alpha, nothing else.
			if b := bodyOf(w); !strings.Contains(b, "alpha") && b != "window.a=1" {
				t.Errorf("%s: 200 %q", target, b)
			}
		}
	}
}

// WR7: only GET and HEAD.
func TestArtifactHostMethods(t *testing.T) {
	a := newArtifactRig(t)
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodOptions, http.MethodPatch} {
		w := a.get("alpha", "/a/alpha/", func(r *req) { r.method = method; r.body = "x" })
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s: %d Allow %q", method, w.Code, w.Header().Get("Allow"))
		}
		if !strings.Contains(w.Header().Get("Content-Security-Policy"), "frame-ancestors") {
			t.Errorf("%s: no frame-ancestors", method)
		}
		for name := range w.Header() {
			if strings.HasPrefix(strings.ToLower(name), "access-control-") {
				t.Errorf("%s: %s", method, name)
			}
		}
	}
}

// WR7: no cookie is read or set, and the app's data is not there.
func TestArtifactHostReadsNoCookie(t *testing.T) {
	a := newArtifactRig(t)
	var seenCookie, seenHost string
	var seenCookies int
	a.s.artifacts = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenCookie, seenHost, seenCookies = r.Header.Get("Cookie"), r.URL.Host, len(r.Cookies())
		w.WriteHeader(200)
	})
	w := a.get("alpha", "/a/alpha/", func(r *req) { r.signIn = true; r.header = map[string]string{"Cookie": "other=1"} })
	if w.Code != 200 || seenCookie != "" || seenCookies != 0 {
		t.Errorf("the handler saw cookies %q (%d)", seenCookie, seenCookies)
	}
	if seenHost != a.key.Host("alpha") {
		t.Errorf("URL.Host = %q, want %q", seenHost, a.key.Host("alpha"))
	}
	if w.Header().Get("Set-Cookie") != "" {
		t.Error("a cookie was set")
	}
	// The real handler sets none either.
	a2 := newArtifactRig(t)
	if w := a2.get("alpha", "/a/alpha/", func(r *req) { r.signIn = true }); w.Header().Get("Set-Cookie") != "" {
		t.Error("a cookie was set")
	}
}

// WR8 (a): the app's endpoints are not on the artifact host, and no handler of
// the app runs there, signed in or not.
func TestArtifactHostHasNoAppEndpoints(t *testing.T) {
	a := newArtifactRig(t)
	for _, c := range []struct{ method, target string }{
		{"POST", "/rpc/Probe/Count"}, {"POST", "/upload"}, {"GET", "/events"}, {"GET", "/auth?t=" + a.secrets.token},
		{"GET", "/open/artifact/alpha"}, {"GET", "/"}, {"GET", "/main.js"}, {"GET", "/index.html"}, {"GET", "/a/"}, {"GET", "/a"},
	} {
		for _, signed := range []bool{false, true} {
			w := a.get("alpha", c.target, func(r *req) {
				r.method, r.signIn, r.body = c.method, signed, "[]"
				r.header = map[string]string{"Origin": "http://" + a.host("alpha"), "Content-Type": "application/json"}
			})
			wantStatus := 404
			if c.method == "POST" {
				wantStatus = 405
			}
			if w.Code != wantStatus || w.Header().Get("Set-Cookie") != "" {
				t.Errorf("%s %s signed=%v: %d", c.method, c.target, signed, w.Code)
			}
			if strings.Contains(bodyOf(w), "<!doctype") {
				t.Errorf("%s %s: the app's page was served", c.method, c.target)
			}
		}
	}
	if a.probe.calls.Load() != 0 {
		t.Error("an app handler ran on the artifact host")
	}
}

// WR8 (b), (c): a request an artifact makes to the app host is refused by the
// cookie rule and by the Origin rule, each alone.
func TestArtifactCannotCallTheApp(t *testing.T) {
	a := newArtifactRig(t)
	artifactOrigin := "http://" + a.host("alpha")
	json := func(r *req) {
		r.method, r.target, r.body = http.MethodPost, "/rpc/Probe/Count", "[]"
	}
	// (b) the Strict cookie is not sent cross-site: no cookie, 401.
	w := a.do(func() req {
		r := req{header: map[string]string{"Origin": artifactOrigin, "Content-Type": "application/json", "Sec-Fetch-Site": "same-site"}}
		json(&r)
		return r
	}())
	if w.Code != 401 && w.Code != 403 {
		t.Errorf("no cookie: %d", w.Code)
	}
	// (c) even with the cookie, the Origin is the artifact's: 403.
	r := req{signIn: true, header: map[string]string{"Origin": artifactOrigin, "Content-Type": "application/json"}}
	json(&r)
	if w := a.do(r); w.Code != 403 {
		t.Errorf("artifact origin with the cookie: %d", w.Code)
	}
	r.target, r.header["Content-Type"] = "/upload", "multipart/form-data; boundary=x"
	if w := a.do(r); w.Code != 403 {
		t.Errorf("upload from the artifact origin: %d", w.Code)
	}
	// (d) no CORS on any of it.
	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("CORS: %q", got)
	}
	if a.probe.calls.Load() != 0 {
		t.Error("a call ran")
	}
}

// WR17: no service worker script on either host.
func TestArtifactHostRefusesServiceWorkers(t *testing.T) {
	a := newArtifactRig(t)
	w := a.get("alpha", "/a/alpha/app.js", func(r *req) { r.header = map[string]string{"Service-Worker": "script"} })
	if w.Code != 403 {
		t.Errorf("%d", w.Code)
	}
}

// Before startup has an artifact source the hosts have nothing.
func TestArtifactHostWithoutSource(t *testing.T) {
	g := newRig(t) // no ArtifactSource
	if w := g.do(req{host: "h0123456789abcdef.localhost:8123", target: "/a/x/"}); w.Code != 404 {
		t.Errorf("%d", w.Code)
	}
}
