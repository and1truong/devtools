package server

import (
	"net/http"
	"testing"
)

// WR4: origin, fetch metadata and content type of every request that changes
// something or streams.
func TestRPCGuards(t *testing.T) {
	g := newRig(t)
	good := "http://" + appHost
	type c struct {
		name   string
		mod    func(*req)
		status int
	}
	for _, tc := range []c{
		{"well-formed", nil, 200},
		{"no Origin", func(r *req) { delete(r.header, "Origin") }, 403},
		{"empty Origin", func(r *req) { r.header["Origin"] = "" }, 403},
		{"artifact origin", func(r *req) { r.header["Origin"] = "http://h0123456789abcdef.localhost:8123" }, 403},
		{"localhost origin", func(r *req) { r.header["Origin"] = "http://localhost:8123" }, 403},
		{"null origin", func(r *req) { r.header["Origin"] = "null" }, 403},
		{"other port", func(r *req) { r.header["Origin"] = "http://127.0.0.1:8124" }, 403},
		{"https", func(r *req) { r.header["Origin"] = "https://127.0.0.1:8123" }, 403},
		{"trailing slash", func(r *req) { r.header["Origin"] = good + "/" }, 403},
		{"upper case", func(r *req) { r.header["Origin"] = "http://127.0.0.1:8123 " }, 403},
		{"cross-site", func(r *req) { r.header["Sec-Fetch-Site"] = "cross-site" }, 403},
		{"same-site", func(r *req) { r.header["Sec-Fetch-Site"] = "same-site" }, 403},
		{"none", func(r *req) { r.header["Sec-Fetch-Site"] = "none" }, 403},
		{"same-origin", func(r *req) { r.header["Sec-Fetch-Site"] = "same-origin" }, 200},
		{"text/plain", func(r *req) { r.header["Content-Type"] = "text/plain" }, 415},
		{"form", func(r *req) { r.header["Content-Type"] = "application/x-www-form-urlencoded" }, 415},
		{"multipart", func(r *req) { r.header["Content-Type"] = "multipart/form-data; boundary=x" }, 415},
		{"no content type", func(r *req) { delete(r.header, "Content-Type") }, 415},
		{"json with charset", func(r *req) { r.header["Content-Type"] = "application/json; charset=utf-8" }, 200},
		{"json with a bad parameter", func(r *req) { r.header["Content-Type"] = "application/json; x" }, 200},
		{"json upper case", func(r *req) { r.header["Content-Type"] = "Application/JSON" }, 200},
		{"json-like", func(r *req) { r.header["Content-Type"] = "application/jsonx" }, 415},
		{"vendor json", func(r *req) { r.header["Content-Type"] = "application/vnd.x+json" }, 415},
		{"not signed in", func(r *req) { r.signIn = false }, 401},
		{"not signed in, bad origin", func(r *req) { r.signIn = false; r.header["Origin"] = "http://evil.com" }, 403},
	} {
		before := g.probe.calls.Load()
		w := g.rpcCall(tc.mod)
		if w.Code != tc.status {
			t.Errorf("%s: %d %s, want %d", tc.name, w.Code, bodyOf(w), tc.status)
		}
		ran := g.probe.calls.Load() != before
		if ran != (tc.status == 200) {
			t.Errorf("%s: handler ran = %v", tc.name, ran)
		}
	}
}

func TestEventsAndOpenFetchSite(t *testing.T) {
	g := newRig(t)
	for _, target := range []string{"/events", "/open/artifact/x"} {
		for site, want := range map[string]bool{"": true, "same-origin": true, "none": true, "same-site": false, "cross-site": false} {
			r := req{target: target, signIn: true, header: map[string]string{}}
			if site != "" {
				r.header["Sec-Fetch-Site"] = site
			}
			// /events would stream: a request that passes the guard and
			// reaches the hub is canceled at once by closing it first.
			g.hub.Close()
			w := g.do(r)
			passed := w.Code != http.StatusForbidden
			if passed != want {
				t.Errorf("%s with Sec-Fetch-Site %q: %d", target, site, w.Code)
			}
		}
	}
}

func TestOnlyGetHeadPostAreRouted(t *testing.T) {
	g := newRig(t)
	for _, m := range []string{http.MethodOptions, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodTrace, "CONNECT", "PROPFIND"} {
		for _, target := range []string{"/", "/rpc/Probe/Count", "/events", "/upload", "/auth", "/main.js"} {
			w := g.do(req{method: m, target: target, signIn: true, header: map[string]string{"Origin": "http://" + appHost, "Content-Type": "application/json"}})
			if w.Code != http.StatusMethodNotAllowed {
				t.Errorf("%s %s: %d", m, target, w.Code)
			}
			if got := w.Header().Get("Access-Control-Allow-Origin"); got != "" {
				t.Errorf("%s %s: CORS header %q", m, target, got)
			}
		}
	}
	if g.probe.calls.Load() != 0 {
		t.Error("a handler ran")
	}
}

func TestHasMediaType(t *testing.T) {
	r, _ := http.NewRequest(http.MethodPost, "/", nil)
	for value, want := range map[string]bool{
		"application/json":                true,
		"application/json; charset=UTF-8": true,
		"APPLICATION/JSON":                true,
		"application/json; x":             true,
		"":                                false,
		"application/":                    false,
		"json":                            false,
		";application/json":               false,
	} {
		r.Header.Set("Content-Type", value)
		if got := hasMediaType(r, "application/json"); got != want {
			t.Errorf("%q: %v", value, got)
		}
	}
}
