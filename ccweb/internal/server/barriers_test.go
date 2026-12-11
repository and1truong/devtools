package server

import (
	"net/http"
	"strings"
	"testing"
)

// WR8: an artifact cannot call the app. Four barriers, each tested alone: the
// request of each test is shaped so that every other barrier would let it
// through, so only the one under test can stop it (the server has no switch to
// turn a barrier off, and a switch would be a hole).

// (a) The artifact host has no endpoint of the app: the app's own, well-formed
// request, cookie and Origin included, finds nothing there. Nothing else in the
// request is wrong, so only the routing of the host stops it.
func TestBarrierAArtifactHostHasNoAppEndpoints(t *testing.T) {
	a := newArtifactRig(t)
	appOrigin := "http://" + appHost
	for _, target := range []string{
		"/rpc/Probe/Count", "/rpc/Probe/Count/", "/upload", "/events", "/auth?t=" + a.secrets.token,
		"/open/artifact/alpha", "/open", "/", "/main.js", "/index.html",
	} {
		for _, method := range []string{http.MethodGet, http.MethodPost} {
			w := a.do(req{
				method: method, host: a.host("alpha"), target: target, signIn: true, body: "[]",
				header: map[string]string{"Origin": appOrigin, "Sec-Fetch-Site": "same-origin", "Content-Type": "application/json"},
			})
			want := http.StatusNotFound
			if method == http.MethodPost {
				want = http.StatusMethodNotAllowed
			}
			if w.Code != want {
				t.Errorf("%s %s on the artifact host: %d, want %d", method, target, w.Code, want)
			}
			if w.Header().Get("Set-Cookie") != "" {
				t.Errorf("%s %s on the artifact host set a cookie", method, target)
			}
		}
	}
	if a.probe.calls.Load() != 0 {
		t.Error("a call of the app ran from the artifact host")
	}
}

// (b) The Strict cookie does not come along with a cross-site request: the
// request has the app's own Origin and no Sec-Fetch-Site, so neither (c) nor
// the site check refuses it; the missing cookie alone does.
func TestBarrierBNoCookieNoApp(t *testing.T) {
	g := newRig(t)
	w := g.rpcCall(func(r *req) { r.signIn = false })
	if w.Code != http.StatusUnauthorized {
		t.Errorf("no cookie: %d, want 401", w.Code)
	}
	// A wrong cookie is no better.
	w = g.rpcCall(func(r *req) {
		r.signIn = false
		r.header["Cookie"] = CookieName(port) + "=" + strings.Repeat("a", 43)
	})
	if w.Code != http.StatusUnauthorized {
		t.Errorf("wrong cookie: %d, want 401", w.Code)
	}
	for _, target := range []string{"/events", "/open/artifact/x", "/", "/main.js"} {
		if w := g.do(req{target: target}); w.Code != http.StatusUnauthorized {
			t.Errorf("GET %s without the cookie: %d, want 401", target, w.Code)
		}
	}
	if g.probe.calls.Load() != 0 {
		t.Error("a call ran without the cookie")
	}
}

// (c) The Origin of a request from an artifact is the artifact's: with the
// cookie present and no fetch metadata, only the Origin rule refuses it.
func TestBarrierCOriginOfTheArtifact(t *testing.T) {
	a := newArtifactRig(t)
	origin := "http://" + a.host("alpha")
	for _, target := range []string{"/rpc/Probe/Count", "/upload"} {
		ctype := "application/json"
		if target == "/upload" {
			ctype = "multipart/form-data; boundary=x"
		}
		w := a.do(req{
			method: http.MethodPost, target: target, signIn: true, body: "[]",
			header: map[string]string{"Origin": origin, "Content-Type": ctype},
		})
		if w.Code != http.StatusForbidden {
			t.Errorf("POST %s from %s: %d, want 403", target, origin, w.Code)
		}
	}
	if a.probe.calls.Load() != 0 {
		t.Error("a call ran with an artifact's Origin")
	}
}

// (d) Nothing the app answers is readable by another origin: no
// Access-Control-* on any answer to a request from an artifact, a refusal or
// not, and its preflight is refused.
func TestBarrierDNoCORS(t *testing.T) {
	a := newArtifactRig(t)
	origin := "http://" + a.host("alpha")
	headers := func(h map[string]string) map[string]string {
		h["Origin"] = origin
		return h
	}
	cases := []req{
		{method: http.MethodOptions, target: "/rpc/Probe/Count", header: headers(map[string]string{"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type"})},
		{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", header: headers(map[string]string{"Content-Type": "application/json"})},
		{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", signIn: true, header: headers(map[string]string{"Content-Type": "application/json"})},
		{target: "/", header: headers(map[string]string{})},
		{target: "/main.js", signIn: true, header: headers(map[string]string{})},
		{target: "/events", header: headers(map[string]string{})},
		{host: a.host("alpha"), target: "/a/alpha/app.js", header: headers(map[string]string{})},
		{host: a.host("alpha"), method: http.MethodOptions, target: "/a/alpha/app.js", header: headers(map[string]string{"Access-Control-Request-Method": "GET"})},
	}
	for _, c := range cases {
		w := a.do(c)
		for name := range w.Header() {
			if strings.HasPrefix(strings.ToLower(name), "access-control-") {
				t.Errorf("%s %s (host %q): %s: %v", c.method, c.target, c.host, name, w.Header()[name])
			}
		}
		if c.method == http.MethodOptions && w.Code != http.StatusMethodNotAllowed {
			t.Errorf("OPTIONS %s (host %q): %d, want 405", c.target, c.host, w.Code)
		}
	}
}

// All four at once, as a hostile page would send it: the call never runs and
// nothing is readable.
func TestArtifactCallToTheAppRunsNothing(t *testing.T) {
	a := newArtifactRig(t)
	origin := "http://" + a.host("alpha")
	for _, site := range []string{"", "cross-site", "same-site"} {
		hdr := map[string]string{"Origin": origin, "Content-Type": "application/json"}
		if site != "" {
			hdr["Sec-Fetch-Site"] = site
		}
		w := a.do(req{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", header: hdr})
		if w.Code != http.StatusForbidden && w.Code != http.StatusUnauthorized {
			t.Errorf("Sec-Fetch-Site %q: %d", site, w.Code)
		}
	}
	if a.probe.calls.Load() != 0 {
		t.Error("a call ran")
	}
}
