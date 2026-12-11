package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/egoist/mygo"

	"devtools/core/appcore"
)

// MyGo serves index.html for a missing path only when it has no extension, so
// a reload or a new window needs every app route to be one. The samples are
// what the route builders give, which router.test.ts holds them to.
func TestSPARoutesServeIndex(t *testing.T) {
	data, err := os.ReadFile("../../testdata/routes.json")
	if err != nil {
		t.Fatal(err)
	}
	var samples []struct {
		Path string `json:"path"`
	}
	if err := json.Unmarshal(data, &samples); err != nil {
		t.Fatal(err)
	}
	if len(samples) < 10 {
		t.Fatalf("only %d samples", len(samples))
	}

	const index = "<!doctype html><title>index</title>"
	files := mygo.FileServer(fstest.MapFS{
		"index.html": {Data: []byte(index)},
		"main.js":    {Data: []byte("export {}")},
	})
	get := func(u *url.URL) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.URL = u
		w := httptest.NewRecorder()
		files.ServeHTTP(w, r)
		return w
	}
	encoded := 0
	for _, s := range samples {
		u, err := url.Parse(s.Path)
		if err != nil {
			t.Errorf("%q: %v", s.Path, err)
			continue
		}
		if err := appcore.CheckRoute(s.Path); err != nil {
			t.Errorf("%q cannot be opened in a new window: %v", s.Path, err)
		}
		if strings.Contains(u.EscapedPath(), "%2F") {
			encoded++
		}
		// As sent, and with its path decoded.
		raw := &url.URL{Path: u.Path, RawQuery: u.RawQuery}
		for _, request := range []*url.URL{u, raw} {
			if ext := path.Ext(request.Path); ext != "" {
				t.Errorf("%q has the extension %q", s.Path, ext)
			}
			if w := get(request); w.Code != http.StatusOK || w.Body.String() != index {
				t.Errorf("%q: %d %q", s.Path, w.Code, w.Body.String())
			}
		}
	}
	if encoded == 0 {
		t.Error("no sample has an encoded slash")
	}
	if w := get(&url.URL{Path: "/assets/x.js"}); w.Code != http.StatusNotFound {
		t.Errorf("a missing file: %d", w.Code)
	}
}
