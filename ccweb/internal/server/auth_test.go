package server

import (
	"bytes"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
)

func TestAuthSetsTheCookie(t *testing.T) {
	g := newRig(t)
	w := g.do(req{target: "/auth?t=" + g.secrets.token})
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("%d %q", w.Code, w.Header().Get("Location"))
	}
	// Exact attributes: no Domain, no Max-Age or Expires, no Secure (http).
	want := "ccweb_8123=" + g.secrets.cookie + "; Path=/; HttpOnly; SameSite=Strict"
	if got := w.Header().Values("Set-Cookie"); len(got) != 1 || got[0] != want {
		t.Fatalf("Set-Cookie = %q\nwant %q", got, want)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("headers: %v", w.Header())
	}
	// The cookie is not the token.
	if g.secrets.cookie == g.secrets.token {
		t.Error("cookie and token are the same secret")
	}
	// What it set signs in.
	if w := g.do(req{target: "/", signIn: true}); w.Code != 200 {
		t.Errorf("signed in: %d", w.Code)
	}
}

func TestCookieNameCarriesThePort(t *testing.T) {
	if CookieName(8123) != "ccweb_8123" || CookieName(1) != "ccweb_1" {
		t.Error(CookieName(8123))
	}
	g := newRig(t)
	// A cookie of another run (another port) does not sign in.
	hr := req{target: "/"}
	w := g.do(hr)
	if w.Code != 401 {
		t.Fatal(w.Code)
	}
	r2 := httpRequestWithCookie(g, "ccweb_9999", g.secrets.cookie)
	if r2 != 401 {
		t.Errorf("a cookie named for another port signed in: %d", r2)
	}
}

func httpRequestWithCookie(g *rig, name, value string) int {
	hr, _ := http.NewRequest(http.MethodGet, "/", nil)
	hr.Host = appHost
	hr.AddCookie(&http.Cookie{Name: name, Value: value})
	w := httptest.NewRecorder()
	g.s.ServeHTTP(w, hr)
	return w.Code
}

func TestAuthRefusesWrongTokens(t *testing.T) {
	g := newRig(t)
	long := strings.Repeat("A", 4000)
	for _, tok := range []string{"", "x", g.secrets.token[:len(g.secrets.token)-1], g.secrets.token + "A", g.secrets.cookie, long, strings.ToUpper(g.secrets.token)} {
		w := g.do(req{target: "/auth?t=" + url.QueryEscape(tok)})
		if w.Code != http.StatusForbidden || w.Header().Get("Set-Cookie") != "" {
			t.Errorf("token %.8q: %d, cookie %q", tok, w.Code, w.Header().Get("Set-Cookie"))
		}
		if body := bodyOf(w); strings.Contains(body, g.secrets.token) || strings.Contains(body, g.secrets.cookie) {
			t.Errorf("the page holds a secret: %s", body)
		}
	}
	if w := g.do(req{target: "/auth"}); w.Code != http.StatusForbidden {
		t.Errorf("no token: %d", w.Code)
	}
	if w := g.do(req{method: http.MethodPost, target: "/auth?t=" + g.secrets.token, header: map[string]string{"Origin": "http://" + appHost}}); w.Code != http.StatusMethodNotAllowed || w.Header().Get("Set-Cookie") != "" {
		t.Errorf("POST /auth: %d", w.Code)
	}
}

func TestCookieValueMustMatch(t *testing.T) {
	g := newRig(t)
	for _, v := range []string{"", "x", g.secrets.token, g.secrets.cookie + "x", g.secrets.cookie[1:]} {
		if code := httpRequestWithCookie(g, CookieName(port), v); code != 401 {
			t.Errorf("cookie %.8q: %d", v, code)
		}
	}
}

func TestNoSecretInAnyReplyOrLog(t *testing.T) {
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	g := newRig(t)
	secrets := []string{g.secrets.token, g.secrets.cookie}
	check := func(what string, text string) {
		for _, s := range secrets {
			if strings.Contains(text, s) {
				t.Errorf("%s holds a secret", what)
			}
		}
	}
	for _, r := range []req{
		{target: "/"}, {target: "/auth?t=wrong"}, {target: "/auth?t=" + g.secrets.token},
		{target: "/main.js", signIn: true}, {target: "/events"}, {target: "/nope.js", signIn: true},
		{method: http.MethodPost, target: "/rpc/Probe/Count", body: "[]", signIn: true, header: map[string]string{"Origin": "http://evil", "Content-Type": "application/json"}},
		{method: http.MethodOptions, target: "/rpc/Probe/Count"},
	} {
		w := g.do(r)
		check(r.target+" body", bodyOf(w))
		for name, values := range w.Header() {
			if name == "Set-Cookie" || name == "Location" {
				continue // the cookie is the one place; /auth redirects to /
			}
			check(r.target+" header "+name, strings.Join(values, ","))
		}
	}
	check("log", logs.String())
	// Printing the secrets or the server shows nothing.
	for _, v := range []any{g.secrets, &g.secrets, g.s.cfg} {
		check("fmt", fmt.Sprintf("%v %+v %#v %s", v, v, v, v))
	}
}

func TestLaunchURL(t *testing.T) {
	g := newRig(t)
	u := g.secrets.LaunchURL(port)
	if u != "http://127.0.0.1:8123/auth?t="+g.secrets.token {
		t.Errorf("url = %s", u)
	}
	// 32 bytes, base64url without padding, and two different runs differ.
	if len(g.secrets.token) != 43 || len(g.secrets.cookie) != 43 || strings.ContainsAny(g.secrets.token, "+/=") {
		t.Errorf("token %q", g.secrets.token)
	}
	other, _ := NewSecrets()
	if other.token == g.secrets.token || other.cookie == g.secrets.cookie {
		t.Error("two runs share a secret")
	}
}
