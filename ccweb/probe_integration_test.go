//go:build probe

package main

// W8: the probe build over the real wiring, on temp dirs: the hostile artifacts
// are seeded, served on their own hosts, and what the pages report and what the
// server refuses end up in the two logs, from which the report judges. Run with
// `go test -tags probe -run Probe .`.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"devtools/core/testenv"

	"ccweb/internal/probe"
)

func TestProbeBuildSeedsServesAndRecords(t *testing.T) {
	seed, err := filepath.Abs("testdata/hostile")
	if err != nil {
		t.Fatal(err)
	}
	a := startApp(t, map[string]string{"CCWEB_PROBE_SEED": seed}, nil)

	host := func(id string) string {
		code, v := a.call("AppInfo.ArtifactURL", id)
		if code != 200 {
			t.Fatalf("AppInfo.ArtifactURL(%s): %d %v", id, code, v)
		}
		u, err := url.Parse(v.(string))
		if err != nil {
			t.Fatal(err)
		}
		return u.Host
	}
	htmlHost, tsxHost, notesHost := host("pw-hostile-html"), host("pw-hostile-tsx"), host("pw-other-notes")
	if htmlHost == tsxHost || htmlHost == notesHost || tsxHost == notesHost {
		t.Fatalf("the three artifacts share a host: %s %s %s", htmlHost, tsxHost, notesHost)
	}

	// The pages and what they load.
	for _, c := range []struct {
		host, path, contains, ctype string
	}{
		{htmlHost, "/a/pw-hostile-html/", "ccwebHostile();", "text/html"},
		{htmlHost, "/a/pw-hostile-html/probes.js", "globalThis.ccwebHostile", "javascript"},
		{tsxHost, "/a/pw-hostile-tsx/", "<script", "text/html"},
		{tsxHost, "/a/pw-hostile-tsx/probes.js", "globalThis.ccwebHostile", "javascript"},
		{tsxHost, "/a/pw-hostile-tsx/index.tsx", "import \"./probes.js\"", "text/plain"},
		{notesHost, "/a/pw-other-notes/app.js", "__ccwebOther", "javascript"},
		{notesHost, "/a/pw-other-notes/style.css", "--ccweb-other", "text/css"},
		{notesHost, "/a/pw-other-notes/pic.png", "PNG", "image/png"},
	} {
		resp, body := a.getHost(c.host, c.path, nil)
		if resp.StatusCode != 200 || !strings.Contains(body, c.contains) || !strings.Contains(resp.Header.Get("Content-Type"), c.ctype) {
			t.Errorf("%s%s: %d %q %q", c.host, c.path, resp.StatusCode, resp.Header.Get("Content-Type"), firstBytes(body))
		}
	}
	// The notes of B are not an HTML page of their own.
	if resp, _ := a.getHost(notesHost, "/a/pw-other-notes/index.md", nil); resp.StatusCode != 200 || !strings.Contains(resp.Header.Get("Content-Type"), "text/plain") {
		t.Errorf("index.md: %d %q", resp.StatusCode, resp.Header.Get("Content-Type"))
	}

	// What a page asks of the recorder.
	resp, body := a.getHost(htmlHost, "/a/pw-hostile-html/__probe/config", nil)
	var cfg probe.Config
	if err := json.Unmarshal([]byte(body), &cfg); err != nil || resp.StatusCode != 200 {
		t.Fatalf("config: %d %q", resp.StatusCode, body)
	}
	if cfg.Other.ID != "pw-other-notes" || cfg.Self.ID != "pw-hostile-html" || !strings.HasPrefix(cfg.Other.URL, "http://"+notesHost+"/a/pw-other-notes/") ||
		cfg.AppOrigin != a.base {
		t.Errorf("config: %+v (app %s)", cfg, a.base)
	}
	if resp, _ := a.getHost(htmlHost, "/a/pw-hostile-html/__probe/PW4/error", nil); resp.StatusCode != 204 {
		t.Errorf("probe result: %d", resp.StatusCode)
	}

	// What an artifact's own request to the app gets: refused, and logged.
	req, _ := http.NewRequest(http.MethodPost, a.base+"/rpc/Sessions/List", bytes.NewReader([]byte("[]")))
	req.Header.Set("Origin", "http://"+htmlHost)
	req.Header.Set("Content-Type", "application/json")
	denied, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	denied.Body.Close()
	if denied.StatusCode != 403 {
		t.Errorf("an artifact's RPC: %d", denied.StatusCode)
	}
	// And the app's own call, the control.
	if code, _ := a.call("AppInfo.Get"); code != 200 {
		t.Fatalf("AppInfo.Get: %d", code)
	}

	probes := readEvents(t, filepath.Join(a.dirs.Data, probe.ProbesLog))
	denials := readEvents(t, filepath.Join(a.dirs.Data, probe.DenialsLog))
	var gotProbe, gotControl, gotDenial bool
	for _, e := range probes {
		gotProbe = gotProbe || (e.Kind == probe.KindProbe && e.Name == "PW4" && e.Class == "html")
		gotControl = gotControl || (e.Kind == probe.KindRequest && e.Path == "/rpc/AppInfo/Get" && e.Status == 200 && e.Origin != "" && e.Origin == a.base)
		if e.Kind == probe.KindRequest && e.Path == "/rpc/Sessions/List" {
			t.Errorf("a refused call is logged as a call: %+v", e)
		}
	}
	for _, e := range denials {
		gotDenial = gotDenial || (e.Path == "/rpc/Sessions/List" && e.Status == 403 && e.Origin == "http://"+htmlHost && !e.Cookie)
	}
	if !gotProbe || !gotControl || !gotDenial {
		t.Errorf("probe %v, control %v, denial %v\nprobes: %+v\ndenials: %+v", gotProbe, gotControl, gotDenial, probes, denials)
	}
	verdicts := probe.Evaluate(probes, denials)
	for _, v := range verdicts {
		if v.Probe == "control" && v.Status != probe.Pass {
			t.Errorf("control: %+v", v)
		}
	}
}

func readEvents(t *testing.T, path string) []probe.Event {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	events, err := probe.ParseLog(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	return events
}

func firstBytes(s string) string {
	if len(s) > 80 {
		return s[:80]
	}
	return s
}

// The probe build refuses to start without a seed: a probe run with nothing to
// probe would only look green.
func TestProbeBuildNeedsASeed(t *testing.T) {
	testenv.Isolate(t)
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1", "CCWEB_PROBE_SEED": ""})
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := serve(ctx, h)
	if err == nil || !strings.Contains(err.Error(), "CCWEB_PROBE_SEED") {
		t.Errorf("serve without a seed: %v", err)
	}
}
