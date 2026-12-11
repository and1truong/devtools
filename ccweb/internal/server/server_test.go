package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"

	"ccweb/internal/rpc"
)

// port is the port the test servers believe they listen on; nothing listens.
const port = 8123

var appHost = "127.0.0.1:8123"

// noHost asks do for a request with an empty Host.
const noHost = "<none>"

// Probe is a bound service that counts its calls, so that a test can tell that
// no handler ran.
type Probe struct{ calls atomic.Int64 }

func (p *Probe) Count() int64 { return p.calls.Add(1) }

// rig is a server over fakes.
type rig struct {
	t       *testing.T
	s       *Server
	probe   *Probe
	secrets Secrets
	hub     *Hub
}

func newRig(t *testing.T) *rig {
	t.Helper()
	secrets, err := NewSecrets()
	if err != nil {
		t.Fatal(err)
	}
	probe := &Probe{}
	d := rpc.New()
	if err := d.Register(probe); err != nil {
		t.Fatal(err)
	}
	hub := newHubAt(0)
	dist := fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html><title>app</title>")},
		"main.js":         {Data: []byte("console.log(1)")},
		"main.css":        {Data: []byte("body{}")},
		"assets/logo.svg": {Data: []byte("<svg/>")},
	}
	s := New(Config{Port: port, Secrets: secrets, Dist: dist, RPC: d, Hub: hub})
	return &rig{t: t, s: s, probe: probe, secrets: secrets, hub: hub}
}

// req is a request for the app host with the cookie, if signedIn.
type req struct {
	method   string
	host     string
	target   string
	header   map[string]string
	body     string
	signIn   bool
	noOrigin bool
}

// do runs a request through the handler.
func (g *rig) do(r req) *httptest.ResponseRecorder {
	g.t.Helper()
	if r.method == "" {
		r.method = http.MethodGet
	}
	switch r.host {
	case "":
		r.host = appHost
	case noHost:
		r.host = ""
	}
	hr := httptest.NewRequest(r.method, r.target, strings.NewReader(r.body))
	hr.Host = r.host
	for k, v := range r.header {
		hr.Header.Set(k, v)
	}
	if r.signIn {
		hr.AddCookie(&http.Cookie{Name: CookieName(port), Value: g.secrets.cookie})
	}
	w := httptest.NewRecorder()
	g.s.ServeHTTP(w, hr)
	return w
}

// rpcCall is a well-formed, signed-in call of Probe.Count.
func (g *rig) rpcCall(mod func(*req)) *httptest.ResponseRecorder {
	r := req{
		method: http.MethodPost, target: "/rpc/Probe/Count", body: `[]`, signIn: true,
		header: map[string]string{
			"Origin":       "http://" + appHost,
			"Content-Type": "application/json",
		},
	}
	if mod != nil {
		mod(&r)
	}
	return g.do(r)
}

func bodyOf(w *httptest.ResponseRecorder) string {
	b, _ := io.ReadAll(w.Result().Body)
	return string(b)
}

func TestRPCRoundTrip(t *testing.T) {
	g := newRig(t)
	w := g.rpcCall(nil)
	if w.Code != 200 || bodyOf(w) != "1" {
		t.Fatalf("%d %s", w.Code, bodyOf(w))
	}
	if g.probe.calls.Load() != 1 {
		t.Fatal("the handler did not run")
	}
	for _, target := range []string{"/rpc/Probe", "/rpc/Probe/", "/rpc/Probe/Count/x", "/rpc//Count", "/rpc/Nope/Count"} {
		w := g.rpcCall(func(r *req) { r.target = target })
		if w.Code != 404 {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
	if w := g.rpcCall(func(r *req) { r.method = http.MethodGet }); w.Code != 405 {
		t.Errorf("GET /rpc: %d", w.Code)
	}
}

func TestStaticFiles(t *testing.T) {
	g := newRig(t)
	for _, c := range []struct {
		target, ctype, cache string
		status               int
	}{
		{"/", "text/html; charset=utf-8", "no-store", 200},
		{"/index.html", "text/html; charset=utf-8", "no-store", 200},
		{"/main.js", "text/javascript; charset=utf-8", "no-cache", 200},
		{"/main.css", "text/css; charset=utf-8", "no-cache", 200},
		{"/assets/logo.svg", "image/svg+xml", "no-cache", 200},
		// App routes get index.html: the last segment has no dot.
		{"/sessions", "text/html; charset=utf-8", "no-store", 200},
		{"/session/abc/def", "text/html; charset=utf-8", "no-store", 200},
		{"/assets", "text/html; charset=utf-8", "no-store", 200},
		// A dotted last segment that is no file is no route.
		{"/nope.js", "", "", 404},
		{"/session/a.jsonl", "", "", 404},
		// Traversal does not leave the bundle.
		{"/../main.js", "text/javascript; charset=utf-8", "no-cache", 200},
		{"/%2e%2e/main.js", "text/javascript; charset=utf-8", "no-cache", 200},
	} {
		w := g.do(req{target: c.target, signIn: true})
		if w.Code != c.status {
			t.Errorf("%s: %d", c.target, w.Code)
			continue
		}
		if c.status != 200 {
			continue
		}
		if got := w.Header().Get("Content-Type"); got != c.ctype {
			t.Errorf("%s: Content-Type %q", c.target, got)
		}
		if got := w.Header().Get("Cache-Control"); got != c.cache {
			t.Errorf("%s: Cache-Control %q, want %q", c.target, got, c.cache)
		}
	}
	// HEAD works, POST does not.
	if w := g.do(req{method: http.MethodHead, target: "/main.js", signIn: true}); w.Code != 200 || bodyOf(w) != "" {
		t.Errorf("HEAD: %d %q", w.Code, bodyOf(w))
	}
	if w := g.do(req{method: http.MethodPost, target: "/main.js", signIn: true, header: map[string]string{"Origin": "http://" + appHost}}); w.Code != 405 {
		t.Errorf("POST /main.js: %d", w.Code)
	}
}

func TestStaticNeedsTheCookie(t *testing.T) {
	g := newRig(t)
	for _, target := range []string{"/", "/main.js", "/sessions", "/open/artifact/x", "/nope.js"} {
		w := g.do(req{target: target})
		if w.Code != 401 || !strings.Contains(bodyOf(w), "not signed in") {
			t.Errorf("%s: %d %s", target, w.Code, bodyOf(w))
		}
		if got := w.Header().Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s: Cache-Control %q", target, got)
		}
	}
}

func TestNotSignedInPageText(t *testing.T) {
	g := newRig(t)
	w := g.do(req{target: "/"})
	want := "This ccweb session is not signed in. Run <code>ccweb open</code> in a terminal."
	if !strings.Contains(bodyOf(w), want) {
		t.Errorf("page: %s", bodyOf(w))
	}
	if NotSignedIn != "This ccweb session is not signed in. Run `ccweb open` in a terminal." {
		t.Errorf("NotSignedIn = %q", NotSignedIn)
	}
}

func TestUnauthenticatedEndpointsAnswerJSON(t *testing.T) {
	g := newRig(t)
	for _, c := range []req{
		{method: http.MethodPost, target: "/rpc/Probe/Count", body: `[]`, header: map[string]string{"Origin": "http://" + appHost, "Content-Type": "application/json"}},
		{target: "/events"},
		{method: http.MethodPost, target: "/upload", header: map[string]string{"Origin": "http://" + appHost, "Content-Type": "multipart/form-data; boundary=x"}},
	} {
		w := g.do(c)
		if w.Code != 401 || strings.TrimSpace(bodyOf(w)) != `{"error":"not signed in"}` {
			t.Errorf("%s: %d %s", c.target, w.Code, bodyOf(w))
		}
		if ct := w.Header().Get("Content-Type"); ct != "application/json" {
			t.Errorf("%s: Content-Type %q", c.target, ct)
		}
	}
	if g.probe.calls.Load() != 0 {
		t.Error("an unauthenticated call ran")
	}
}

func TestStubsUntilW6(t *testing.T) {
	g := newRig(t)
	w := g.do(req{method: http.MethodPost, target: "/upload", signIn: true, body: "x",
		header: map[string]string{"Origin": "http://" + appHost, "Content-Type": "multipart/form-data; boundary=x"}})
	if w.Code != 404 {
		t.Errorf("/upload: %d", w.Code)
	}
	for _, target := range []string{"/open/artifact/abc", "/open/artifact/abc?file=a.html"} {
		if w := g.do(req{target: target, signIn: true}); w.Code != 404 {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
	// The artifact host answers nothing yet, whatever it is asked.
	for _, target := range []string{"/a/abc/", "/_vendor/x/y.js", "/rpc/Probe/Count", "/events", "/auth?t=x", "/"} {
		w := g.do(req{host: "h0123456789abcdef.localhost:8123", target: target, signIn: true})
		if w.Code != 404 {
			t.Errorf("artifact host %s: %d", target, w.Code)
		}
		if w.Header().Get("Set-Cookie") != "" {
			t.Errorf("artifact host %s sets a cookie", target)
		}
	}
	if g.probe.calls.Load() != 0 {
		t.Error("a handler ran")
	}
}

func TestServiceWorkerScriptRefused(t *testing.T) {
	g := newRig(t)
	for _, host := range []string{appHost, "h0123456789abcdef.localhost:8123"} {
		for _, target := range []string{"/", "/sw.js", "/a/x/sw.js"} {
			w := g.do(req{host: host, target: target, signIn: true, header: map[string]string{"Service-Worker": "script"}})
			if w.Code != 403 {
				t.Errorf("%s %s: %d", host, target, w.Code)
			}
		}
	}
}
