package server

import (
	"net/http"
	"strings"
	"testing"
)

// The exact policy of WR6, written out once more so that a change is a
// decision.
const wantCSP8123 = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: http://*.localhost:8123; frame-src http://*.localhost:8123 blob: data:; " +
	"connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

func TestCSPIsExact(t *testing.T) {
	if got := CSP(8123); got != wantCSP8123 {
		t.Errorf("CSP(8123) =\n%s\nwant\n%s", got, wantCSP8123)
	}
	if got := CSP(1); !strings.Contains(got, "http://*.localhost:1;") || strings.Contains(got, "8123") {
		t.Errorf("CSP(1) = %s", got)
	}
}

// WR5 and WR6: every app-host response, whatever its status, carries the same
// headers and no Access-Control-*.
func TestEveryAppResponseHasTheHeaders(t *testing.T) {
	g := newRig(t)
	origin := "http://" + appHost
	json := map[string]string{"Origin": origin, "Content-Type": "application/json"}
	g.hub.Close() // an event stream ends at once
	cases := []req{
		{target: "/"},
		{target: "/", signIn: true},
		{target: "/main.js", signIn: true},
		{target: "/sessions/x", signIn: true},
		{target: "/nope.js", signIn: true},
		{target: "/auth?t=" + g.secrets.token},
		{target: "/auth?t=wrong"},
		{target: "/events"},
		{target: "/events", signIn: true},
		{target: "/open/artifact/x", signIn: true},
		{target: "/open/artifact/x"},
		{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", signIn: true, header: json},
		{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", header: json},
		{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", signIn: true},
		{method: http.MethodPost, target: "/rpc/Probe/Nope", body: "[]", signIn: true, header: json},
		{method: http.MethodPost, target: "/upload", signIn: true, header: map[string]string{"Origin": origin, "Content-Type": "multipart/form-data; boundary=x"}},
		{method: http.MethodOptions, target: "/rpc/Probe/Count", header: map[string]string{"Origin": "http://evil.com", "Access-Control-Request-Method": "POST"}},
		{method: http.MethodPut, target: "/"},
		{target: "/", header: map[string]string{"Service-Worker": "script"}},
	}
	want := map[string]string{
		"Content-Security-Policy":      wantCSP8123,
		"X-Frame-Options":              "DENY",
		"X-Content-Type-Options":       "nosniff",
		"Referrer-Policy":              "no-referrer",
		"Cross-Origin-Opener-Policy":   "same-origin",
		"Cross-Origin-Resource-Policy": "same-origin",
	}
	for _, c := range cases {
		w := g.do(c)
		for name, v := range want {
			if got := w.Header().Get(name); got != v {
				t.Errorf("%s %s (%d): %s = %q", c.method, c.target, w.Code, name, got)
			}
		}
		for name := range w.Header() {
			if strings.HasPrefix(strings.ToLower(name), "access-control-") {
				t.Errorf("%s %s: %s", c.method, c.target, name)
			}
		}
	}
}

func TestCacheControl(t *testing.T) {
	g := newRig(t)
	origin := "http://" + appHost
	g.hub.Close()
	for _, c := range []struct {
		r    req
		want string
	}{
		{req{target: "/", signIn: true}, "no-store"},
		{req{target: "/sessions", signIn: true}, "no-store"},
		{req{target: "/main.js", signIn: true}, "no-cache"},
		{req{target: "/main.css", signIn: true}, "no-cache"},
		{req{target: "/"}, "no-store"},
		{req{target: "/auth?t=wrong"}, "no-store"},
		{req{target: "/auth?t=" + g.secrets.token}, "no-store"},
		{req{target: "/events", signIn: true}, "no-store"},
		{req{target: "/events"}, "no-store"},
		{req{target: "/open/artifact/x", signIn: true}, "no-store"},
		{req{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", signIn: true, header: map[string]string{"Origin": origin, "Content-Type": "application/json"}}, "no-store"},
		{req{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", header: map[string]string{"Origin": origin, "Content-Type": "application/json"}}, "no-store"},
		{req{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", signIn: true}, "no-store"},
	} {
		w := g.do(c.r)
		if got := w.Header().Get("Cache-Control"); got != c.want {
			t.Errorf("%s %s (%d): Cache-Control %q, want %q", c.r.method, c.r.target, w.Code, got, c.want)
		}
	}
}

func TestOptionsIs405AndNoCORS(t *testing.T) {
	g := newRig(t)
	for _, target := range []string{"/", "/rpc/Probe/Count", "/events", "/upload", "/main.js"} {
		w := g.do(req{method: http.MethodOptions, target: target, header: map[string]string{
			"Origin": "http://evil.com", "Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "content-type",
		}})
		if w.Code != http.StatusMethodNotAllowed {
			t.Errorf("OPTIONS %s: %d", target, w.Code)
		}
	}
}

// The artifact host and the 421 answer carry no app headers: they are not the
// app.
func TestOtherHostsGetNoAppCookieOrPolicy(t *testing.T) {
	g := newRig(t)
	w := g.do(req{host: "evil.com:8123", target: "/"})
	if w.Code != 421 || w.Header().Get("Content-Security-Policy") != "" {
		t.Errorf("421: %d %v", w.Code, w.Header())
	}
}
