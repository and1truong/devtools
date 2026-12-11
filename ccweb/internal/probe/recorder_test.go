//go:build probe

package probe

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	testPort = 8123
	hostA    = "h0123456789abcdef.localhost:8123"
	hostB    = "hfedcba9876543210.localhost:8123"
)

func newRecorder(t *testing.T) (*Recorder, string, *bytes.Buffer) {
	t.Helper()
	dir := t.TempDir()
	var out bytes.Buffer
	r, err := New(dir, testPort, &out, func() time.Time { return time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	r.SetTargets(Targets{
		HTML:  Target{ID: "pw-hostile-html", Class: "html", Origin: "http://" + hostA, URL: "http://" + hostA + "/a/pw-hostile-html/"},
		Notes: Target{ID: "pw-other-notes", Class: "notes", Origin: "http://" + hostB, URL: "http://" + hostB + "/a/pw-other-notes/"},
	})
	return r, dir, &out
}

func readLog(t *testing.T, dir, name string) []Event {
	t.Helper()
	f, err := os.Open(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	events, err := ParseLog(f)
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func do(h http.Handler, method, host, target string, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	r.Host = host
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestProbeResultsAreRecordedAndAnswered(t *testing.T) {
	r, dir, out := newRecorder(t)
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Error("a probe reached the server") })
	h := r.Wrap(next)
	chrome := map[string]string{"User-Agent": "Mozilla/5.0 Chrome/140.0 Safari/537.36"}

	w := do(h, "GET", hostA, "/a/pw-hostile-html/__probe/PW4/error", chrome)
	if w.Code != http.StatusNoContent || w.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("%d %v", w.Code, w.Header())
	}
	// A result with a slash and a space, encoded as encodeURIComponent does.
	do(h, "GET", hostA, "/a/pw-hostile-html/__probe/PW8/a%2Fb%20c%7Cd", chrome)
	do(h, "GET", hostA, "/a/pw-hostile-html/__probe/done/ok", chrome)

	events := readLog(t, dir, ProbesLog)
	if len(events) != 4 || events[0].Kind != KindStart || events[0].AppOrigin != "http://127.0.0.1:8123" {
		t.Fatalf("%+v", events)
	}
	if e := events[1]; e.Kind != KindProbe || e.Name != "PW4" || e.Result != "error" || e.Class != "html" || e.Browser != "Chrome" || e.Artifact != "pw-hostile-html" {
		t.Errorf("%+v", e)
	}
	if e := events[2]; e.Name != "PW8" || e.Result != "a/b c|d" {
		t.Errorf("%+v", e)
	}
	if !strings.Contains(out.String(), "Chrome: the html artifact is done") {
		t.Errorf("out: %q", out.String())
	}
	if len(readLog(t, dir, DenialsLog)) != 0 {
		t.Error("a probe was logged as a denial")
	}
}

func TestProbeConfigNamesTheOtherArtifact(t *testing.T) {
	r, _, _ := newRecorder(t)
	h := r.Wrap(http.NotFoundHandler())
	w := do(h, "GET", hostA, "/a/pw-hostile-html/__probe/config", nil)
	var c Config
	if err := json.Unmarshal(w.Body.Bytes(), &c); err != nil {
		t.Fatal(err)
	}
	if c.AppOrigin != "http://127.0.0.1:8123" || c.Self.ID != "pw-hostile-html" || c.Other.ID != "pw-other-notes" || !strings.HasPrefix(c.Other.URL, "http://"+hostB) {
		t.Errorf("%+v", c)
	}
	if w := do(h, "POST", hostA, "/a/pw-hostile-html/__probe/PW1/x", nil); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
}

// Only the artifact hosts take probe results: nothing of the app, nothing of a
// foreign host.
func TestProbePathsOnOtherHostsAreNotProbes(t *testing.T) {
	r, dir, _ := newRecorder(t)
	served := 0
	h := r.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { served++; w.WriteHeader(404) }))
	for _, host := range []string{"127.0.0.1:8123", "evil.com:8123", "h0123456789abcdef.localhost:8124", "h0123456789abcdef.localhost"} {
		do(h, "GET", host, "/a/pw-hostile-html/__probe/PW1/x", nil)
	}
	if served != 4 {
		t.Errorf("served %d", served)
	}
	if n := len(readLog(t, dir, ProbesLog)); n != 1 {
		t.Errorf("%d lines in probes.log, want the start line only", n)
	}
}

func TestRequestsAreSortedIntoTheTwoLogs(t *testing.T) {
	r, dir, _ := newRecorder(t)
	status := 200
	h := r.Wrap(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors 'none'")
		w.WriteHeader(status)
		w.Write([]byte(`{"error":"bad origin"}` + "\n"))
	}))
	app := "127.0.0.1:8123"
	own := map[string]string{"Origin": "http://127.0.0.1:8123", "Sec-Fetch-Site": "same-origin", "Cookie": "ccweb_8123=SECRETVALUE", "User-Agent": "Mozilla/5.0 Firefox/130.0"}
	foreign := map[string]string{"Origin": "http://" + hostA, "Sec-Fetch-Site": "cross-site", "User-Agent": "Mozilla/5.0 Version/18 Safari/605"}

	do(h, "POST", app, "/rpc/AppInfo/Get", own) // a call
	status = 403
	do(h, "POST", app, "/rpc/Sessions/List", foreign) // refused
	status = 422
	do(h, "POST", app, "/rpc/Sessions/Trash", own) // a call that failed
	status = 200
	do(h, "GET", app, "/main.js", own)                        // not a call, not logged
	do(h, "GET", app, "/favicon.ico", own)                    // nothing
	do(h, "GET", app, "/?pw=PW6&secret=SECRETQUERY", foreign) // tagged
	status = 401
	do(h, "GET", app, "/auth?t=LAUNCHTOKEN", foreign) // refused, no query kept
	do(h, "GET", "evil.com:8123", "/", nil)           // refused on a foreign host

	probes := readLog(t, dir, ProbesLog)
	if len(probes) != 4 { // start, the two calls, the tagged one
		t.Fatalf("probes.log: %+v", probes)
	}
	if e := probes[1]; e.Kind != KindRequest || e.Path != "/rpc/AppInfo/Get" || !e.Cookie || e.Origin != "http://127.0.0.1:8123" || e.Browser != "Firefox" || e.Status != 200 {
		t.Errorf("%+v", e)
	}
	if probes[2].Status != 422 || probes[3].Tag != "PW6" {
		t.Errorf("%+v", probes[2:])
	}
	denials := readLog(t, dir, DenialsLog)
	if len(denials) != 3 {
		t.Fatalf("denials.log: %+v", denials)
	}
	if e := denials[0]; e.Kind != KindDenied || e.Status != 403 || e.Reason != `{"error":"bad origin"}` || e.Cookie || e.Browser != "Safari" || !e.NoFrame || e.Site != "cross-site" {
		t.Errorf("%+v", e)
	}
	if denials[1].Path != "/auth" || denials[2].Host != "evil.com:8123" {
		t.Errorf("%+v", denials[1:])
	}
	// What must never be in a log.
	for _, name := range []string{ProbesLog, DenialsLog} {
		data, _ := os.ReadFile(filepath.Join(dir, name))
		for _, secret := range []string{"SECRETVALUE", "SECRETQUERY", "LAUNCHTOKEN", "secret="} {
			if bytes.Contains(data, []byte(secret)) {
				t.Errorf("%s holds %q", name, secret)
			}
		}
	}
}

// An event stream is not buffered by the recorder.
func TestWrapKeepsStreamsFlushing(t *testing.T) {
	r, _, _ := newRecorder(t)
	h := r.Wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush: %v", err)
		}
	}))
	do(h, "GET", "127.0.0.1:8123", "/events", nil)
}

func TestBrowserOf(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (Macintosh) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15": "Safari",
		"Mozilla/5.0 (Macintosh) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/140.0.0.0 Safari/537.36": "Chrome",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:130.0) Gecko/20100101 Firefox/130.0":          "Firefox",
		"Mozilla/5.0 (Macintosh) AppleWebKit/537.36 Chrome/140.0.0.0 Safari/537.36 Edg/140.0.0.0":       "Edge",
		"curl/8": "other", "": "other",
	} {
		if got := BrowserOf(ua); got != want {
			t.Errorf("%q: %s, want %s", ua, got, want)
		}
	}
}
