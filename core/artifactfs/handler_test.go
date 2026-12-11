package artifactfs

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"devtools/core/tsxvendor"
	"devtools/core/tsxvendor/tsxvendortest"
)

const secret = "OUTSIDE-THE-ITEM"

// items makes an items folder with the artifact "demo", another one, and files
// and symlinks that no request for "demo" may reach.
func items(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "items")
	write := func(name, content string) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	link := func(target, name string) {
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(name))); err != nil {
			t.Fatal(err)
		}
	}
	write("secret.txt", secret)
	write("outside/index.html", secret)
	write("items/loose.txt", secret)
	write("items/other/data.txt", secret)
	write("items/demo/index.html", "<p>demo</p>")
	write("items/demo/css/site.css", "body{}")
	write("items/demo/inner.txt", "inner")
	write("items/new/index.html", "reserved")
	write("items/trash/index.html", "reserved")
	write("items/Demo2/index.html", "bad id")
	link(filepath.Join(root, "secret.txt"), "items/demo/absolute")
	link(filepath.Join("..", "loose.txt"), "items/demo/relative")
	link(filepath.Join("..", "other"), "items/demo/sibling")
	link(filepath.Join("..", "..", "outside"), "items/escape")
	link("inner.txt", "items/demo/within")
	return dir
}

func get(h http.Handler, method, url string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, url, strings.NewReader("")))
	return w
}

// Addresses of items on their own hosts (R1).
func on(id string) string { return "artifact://" + testKey.Host(id) }

// bundle is a vendor bundle that passed the startup check.
func bundle(t *testing.T) *tsxvendor.Bundle {
	t.Helper()
	b, err := tsxvendor.Load(tsxvendortest.Bundle())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// records is a database that has the records given and, for every other id, an
// HTML one, so that a refusal is not for want of a record.
func records(given map[string]Record) func(context.Context, string) (Record, bool, error) {
	return func(_ context.Context, id string) (Record, bool, error) {
		if r, ok := given[id]; ok {
			return r, true, nil
		}
		return Record{Title: id, Entry: "index.html"}, true, nil
	}
}

func handlerOn(src Source) http.Handler {
	src.Key = testKey
	return Handler(func() (Source, bool) { return src, true })
}

func handlerFor(t *testing.T, dir string) http.Handler {
	t.Helper()
	return handlerOn(Source{Items: dir, Find: records(nil), Vendor: bundle(t)})
}

func notReady() (Source, bool) { return Source{}, false }

func TestHandlerServesFilesOfTheItem(t *testing.T) {
	h := handlerFor(t, items(t))
	for url, want := range map[string][2]string{
		on("demo") + "/a/demo/":             {"text/html", "<p>demo</p>"},
		on("demo") + "/a/demo/index.html":   {"text/html", "<p>demo</p>"},
		on("demo") + "/a/demo/?v=1":         {"text/html", "<p>demo</p>"},
		on("demo") + "/a/demo/css/site.css": {"text/css", "body{}"},
		on("demo") + "/a/demo/within":       {"text/plain", "inner"},
	} {
		w := get(h, http.MethodGet, url)
		if w.Code != http.StatusOK || w.Body.String() != want[1] || !strings.HasPrefix(w.Header().Get("Content-Type"), want[0]) {
			t.Errorf("%s: %d %q %q", url, w.Code, w.Header().Get("Content-Type"), w.Body.String())
		}
	}
	w := get(h, http.MethodHead, on("demo")+"/a/demo/inner.txt")
	if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "5" {
		t.Errorf("HEAD: %d %q %q", w.Code, w.Header().Get("Content-Length"), w.Body.String())
	}
}

func TestHandlerRefusesOtherMethods(t *testing.T) {
	dir := items(t)
	for _, h := range []http.Handler{handlerFor(t, dir), Handler(notReady)} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			w := get(h, method, on("demo")+"/a/demo/index.html")
			if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" || w.Body.Len() != 0 {
				t.Errorf("%s: %d %q", method, w.Code, w.Body.String())
			}
		}
	}
}

func TestHandlerBeforeStartup(t *testing.T) {
	h := Handler(notReady)
	if w := get(h, http.MethodGet, on("demo")+"/a/demo/"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("%d", w.Code)
	}
}

func TestHandlerConfinement(t *testing.T) {
	h := handlerFor(t, items(t))
	for _, url := range []string{
		// Traversal: plain, percent-encoded dots, encoded slashes.
		on("demo") + "/a/demo/../../secret.txt",
		on("demo") + "/a/demo/%2e%2e/%2e%2e/secret.txt",
		on("demo") + "/a/demo/..%2f..%2fsecret.txt",
		on("demo") + "/a/demo/%2e%2e%2floose.txt",
		on("demo") + "/a/demo/..%2fother%2fdata.txt",
		on("demo") + "/a/demo/css%2f..%2f..%2floose.txt",
		on("demo") + "/a/demo/./index.html",
		on("demo") + "/a/%2e%2e/secret.txt",
		on("demo") + "/a/../secret.txt",
		// Absolute paths.
		on("demo") + "/a/demo//etc/hosts",
		on("demo") + "/a/demo/%2fetc%2fhosts",
		on("demo") + "//a/demo/index.html",
		// Symlinks leading out of the item, or the item out of items.
		on("demo") + "/a/demo/absolute",
		on("demo") + "/a/demo/relative",
		on("demo") + "/a/demo/sibling/data.txt",
		on("escape") + "/a/escape/",
		on("escape") + "/a/escape/index.html",
		// Not a file, or nothing there.
		on("demo") + "/a/demo/css",
		on("demo") + "/a/demo/css/",
		on("demo") + "/a/demo/missing",
		on("demo") + "/a/demo/index.html/x",
		on("demo") + "/a/demo/%00",
		// Not an artifact id.
		on("demo") + "/a/demo",
		on("unknown") + "/a/unknown/",
		on("new") + "/a/new/",
		on("trash") + "/a/trash/",
		on("Demo2") + "/a/Demo2/",
		on("-demo") + "/a/-demo/",
		on("demo") + "/a//index.html",
		on("demo") + "/a/",
		// Other paths.
		on("demo") + "/",
		on("demo") + "/loose.txt",
		on("demo") + "/demo/index.html",
		on("demo") + "/_vendor/000000000000/react.js",
		// Not the host of the id: that of another artifact, S7b's shared one,
		// none, and near misses.
		on("other") + "/a/demo/index.html",
		on("demo") + "/a/other/data.txt",
		"artifact://files/a/demo/index.html",
		"artifact://other/a/demo/index.html",
		"artifact://demo/a/demo/index.html",
		"artifact:///a/demo/index.html",
		on("demo") + ":80/a/demo/index.html",
		on("demo") + ".example/a/demo/index.html",
		"artifact://x" + testKey.Host("demo") + "/a/demo/index.html",
	} {
		w := get(h, http.MethodGet, url)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: %d %q", url, w.Code, w.Body.String())
		}
		if strings.Contains(w.Body.String(), secret) {
			t.Errorf("%s: leaked", url)
		}
	}
}

// The other artifact is served on its own host, so a refusal on another is for
// the host alone.
func TestHandlerServesEachItemOnItsOwnHost(t *testing.T) {
	h := handlerFor(t, items(t))
	if w := get(h, http.MethodGet, on("other")+"/a/other/data.txt"); w.Code != http.StatusOK || w.Body.String() != secret {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

// MyGo sets CORS headers on the response before the handler runs, for any page
// of a handled scheme. None may reach the webview.
func TestHandlerTakesBackCORS(t *testing.T) {
	h := handlerFor(t, items(t))
	for _, c := range []struct {
		method, url string
		status      int
	}{
		{http.MethodGet, on("demo") + "/a/demo/index.html", http.StatusOK},
		{http.MethodHead, on("demo") + "/a/demo/index.html", http.StatusOK},
		{http.MethodGet, on("demo") + "/a/demo/missing", http.StatusNotFound},
		{http.MethodPut, on("demo") + "/a/demo/index.html", http.StatusMethodNotAllowed},
	} {
		w := httptest.NewRecorder()
		w.Header().Set("Access-Control-Allow-Origin", on("other"))
		w.Header().Set("Access-Control-Expose-Headers", "*")
		r := httptest.NewRequest(c.method, c.url, strings.NewReader(""))
		r.Header.Set("Origin", on("other"))
		h.ServeHTTP(w, r)
		if w.Code != c.status {
			t.Errorf("%s %s: %d", c.method, c.url, w.Code)
		}
		for name := range w.Result().Header {
			if strings.HasPrefix(name, "Access-Control-") {
				t.Errorf("%s %s: %s: %q", c.method, c.url, name, w.Result().Header.Get(name))
			}
		}
	}
}

// Spec 09 line 51: an empty path is the entry, a path ending in "/" the
// index.html of that folder.
func TestHandlerPaths(t *testing.T) {
	dir := items(t)
	write := func(name, content string) {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("notes/index.md", "# Notes")
	write("notes/sub/index.html", "<p>sub</p>")
	h := handlerOn(Source{Items: dir, Find: records(map[string]Record{"notes": {Entry: "index.md"}}), Vendor: bundle(t)})
	for path, want := range map[string][2]string{
		"":               {"text/plain; charset=utf-8", "# Notes"},
		"index.md":       {"text/plain; charset=utf-8", "# Notes"},
		"sub/":           {"text/html; charset=utf-8", "<p>sub</p>"},
		"sub/index.html": {"text/html; charset=utf-8", "<p>sub</p>"},
	} {
		w := get(h, http.MethodGet, on("notes")+"/a/notes/"+path)
		if w.Code != http.StatusOK || w.Body.String() != want[1] || w.Header().Get("Content-Type") != want[0] {
			t.Errorf("%q: %d %q %q", path, w.Code, w.Header().Get("Content-Type"), w.Body.String())
		}
	}
	// No listing, with or without the slash, and no index.html to stand for the
	// entry of an artifact that has another.
	for _, path := range []string{"sub", "index.html", "/", "sub//"} {
		if w := get(h, http.MethodGet, on("notes")+"/a/notes/"+path); w.Code != http.StatusNotFound {
			t.Errorf("%q: %d %q", path, w.Code, w.Body.String())
		}
	}
}

// Spec 09 lines 51 and 53: no record is 404, a failing database 500, and the
// database is not asked about a request that is refused by its address.
func TestHandlerLookup(t *testing.T) {
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var asked []string
	h := handlerOn(Source{Items: items(t), Vendor: bundle(t), Find: func(_ context.Context, id string) (Record, bool, error) {
		asked = append(asked, id)
		if id == "other" {
			return Record{}, false, errors.New("disk I/O error in /secret/place")
		}
		return Record{}, false, nil
	}})
	// The folder and the file are there: only the record is missing.
	if w := get(h, http.MethodGet, on("demo")+"/a/demo/index.html"); w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "demo</p>") {
		t.Errorf("no record: %d %q", w.Code, w.Body.String())
	}
	if w := get(h, http.MethodGet, on("other")+"/a/other/data.txt"); w.Code != http.StatusInternalServerError || strings.TrimSpace(w.Body.String()) != "internal error" {
		t.Errorf("database error: %d %q", w.Code, w.Body.String())
	}
	for _, url := range []string{on("other") + "/a/demo/index.html", on("Demo2") + "/a/Demo2/", on("new") + "/a/new/", on("demo") + "/b/demo/"} {
		get(h, http.MethodGet, url)
	}
	get(h, http.MethodPost, on("demo")+"/a/demo/index.html")
	if strings.Join(asked, " ") != "demo other" {
		t.Errorf("the database was asked about %q", asked)
	}
}

func checkStandardHeaders(t *testing.T, what string, w *httptest.ResponseRecorder, cache string) {
	t.Helper()
	header := w.Result().Header
	if header.Get("Cache-Control") != cache || header.Get("X-Content-Type-Options") != "nosniff" || header.Get("Referrer-Policy") != "no-referrer" {
		t.Errorf("%s: headers %v", what, header)
	}
	for _, absent := range []string{"X-Frame-Options", "Content-Security-Policy"} {
		if header.Get(absent) != "" {
			t.Errorf("%s: %s is set", what, absent)
		}
	}
}

// Spec 09 line 53 (types and headers) and R12: everything under /a/<id>/ but an
// image may be loaded by pages of its own origin only.
func TestHandlerContentTypesAndHeaders(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "demo"), 0o700); err != nil {
		t.Fatal(err)
	}
	png := "\x89PNG\r\n\x1a\n0000"
	files := []struct {
		name, content, want string
		image               bool
	}{
		{"page.html", "<p>x</p>", "text/html", false},
		{"page.HTM", "<p>x</p>", "text/html", false},
		{"site.css", "body{}", "text/css", false},
		{"app.js", "x()", "javascript", false},
		{"module.mjs", "x()", "javascript", false},
		{"data.json", "{}", "application/json", false},
		{"readme.md", "<script>x()</script>", "text/plain; charset=utf-8", false},
		{"Index.TSX", "<p/>", "text/plain; charset=utf-8", false},
		{"util.ts", "export {}", "text/plain; charset=utf-8", false},
		{"part.jsx", "<p/>", "text/plain; charset=utf-8", false},
		{"font.unknownext", "plain words", "text/plain", false},
		{"noext", "<!doctype html><p>x</p>", "text/html", false},
		{"blob", "\x00\x01\x02", "application/octet-stream", false},
		{"module.wasm", "\x00asm", "application/wasm", false},
		{"doc.pdf", "%PDF-1.4", "application/pdf", false},
		{"pic.png", png, "image/png", true},
		{"pic.JPG", "x", "image/jpeg", true},
		{"pic.jpeg", "x", "image/jpeg", true},
		{"pic.gif", "x", "image/gif", true},
		{"pic.webp", "x", "image/webp", true},
		{"pic.svg", "<svg/>", "image/svg+xml", true},
		{"sniffed", png, "image/png", true},
		// The extension decides, not the content.
		{"not-an-image.js", png, "javascript", false},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, "demo", f.name), []byte(f.content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	h := handlerFor(t, dir)
	for _, f := range files {
		url := on("demo") + "/a/demo/" + f.name
		corp := "same-origin"
		if f.image {
			corp = ""
		}
		check := func(what string, w *httptest.ResponseRecorder, status int) {
			t.Helper()
			if w.Code != status {
				t.Errorf("%s %s: %d", what, f.name, w.Code)
			}
			if got := w.Result().Header.Get("Cross-Origin-Resource-Policy"); got != corp {
				t.Errorf("%s %s: Cross-Origin-Resource-Policy %q, want %q", what, f.name, got, corp)
			}
			checkStandardHeaders(t, what+" "+f.name, w, "no-cache")
		}
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			w := get(h, method, url)
			check(method, w, http.StatusOK)
			if got := w.Header().Get("Content-Type"); !strings.Contains(got, f.want) {
				t.Errorf("%s: Content-Type %q, want %q", f.name, got, f.want)
			}
			if method == http.MethodGet && w.Body.String() != f.content {
				t.Errorf("%s: %q", f.name, w.Body.String())
			}
		}
		// A range and a condition (spec 09 line 53), which keep the policy of
		// the file.
		request := func(name, value string) *httptest.ResponseRecorder {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, url, nil)
			r.Header.Set(name, value)
			h.ServeHTTP(w, r)
			return w
		}
		w := request("Range", "bytes=0-0")
		check("range", w, http.StatusPartialContent)
		if w.Body.String() != f.content[:1] {
			t.Errorf("range %s: %q", f.name, w.Body.String())
		}
		check("condition", request("If-Modified-Since", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat)), http.StatusNotModified)
	}
	// Errors under /a/ carry it too.
	for what, w := range map[string]*httptest.ResponseRecorder{
		"missing picture": get(h, http.MethodGet, on("demo")+"/a/demo/gone.png"),
		"wrong host":      get(h, http.MethodGet, on("other")+"/a/demo/pic.png"),
		"method":          get(h, http.MethodPost, on("demo")+"/a/demo/pic.png"),
		"not ready":       get(Handler(notReady), http.MethodGet, on("demo")+"/a/demo/pic.png"),
	} {
		if w.Code < 400 || w.Result().Header.Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Errorf("%s: %d %v", what, w.Code, w.Result().Header)
		}
		if w.Code != http.StatusServiceUnavailable {
			checkStandardHeaders(t, what, w, "no-cache")
		}
	}
}

// R1 and spec 09 line 55: the scripts of the manifest and the manifest, at the
// hash of the bundle, on any artifact host. Nothing else.
func TestHandlerVendor(t *testing.T) {
	b := bundle(t)
	h := handlerOn(Source{Items: t.TempDir(), Find: records(nil), Vendor: b})
	vendor := "/_vendor/" + b.Hash + "/"
	contents := tsxvendortest.Contents()
	served := 0
	for _, f := range b.Files {
		w := get(h, http.MethodGet, on("demo")+vendor+f.Name)
		if !strings.HasSuffix(f.Name, ".js") {
			if w.Code != http.StatusNotFound {
				t.Errorf("%s: %d", f.Name, w.Code)
			}
			continue
		}
		served++
		if w.Code != http.StatusOK || w.Body.String() != contents[f.Name] || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
			t.Errorf("%s: %d %q %q", f.Name, w.Code, w.Header().Get("Content-Type"), w.Body.String())
		}
		if got := w.Header().Get("Cross-Origin-Resource-Policy"); got != "same-origin" {
			t.Errorf("%s: Cross-Origin-Resource-Policy %q", f.Name, got)
		}
		checkStandardHeaders(t, f.Name, w, "public, max-age=31536000, immutable")
	}
	if served != 5 {
		t.Errorf("%d scripts served", served)
	}
	// Another artifact's host, and one of no artifact there is.
	for _, host := range []string{on("other"), "artifact://h0000000000000000"} {
		if w := get(h, http.MethodHead, host+vendor+"react.js"); w.Code != http.StatusOK || w.Body.Len() != 0 {
			t.Errorf("HEAD on %s: %d", host, w.Code)
		}
	}
	w := get(h, http.MethodGet, on("demo")+vendor+"manifest.json")
	var m tsxvendor.Manifest
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" || json.Unmarshal(w.Body.Bytes(), &m) != nil || m.Hash != b.Hash {
		t.Errorf("manifest: %d %q %q", w.Code, w.Header().Get("Content-Type"), w.Body.String())
	}
	checkStandardHeaders(t, "manifest", w, "public, max-age=31536000, immutable")

	for _, url := range []string{
		on("demo") + "/_vendor/000000000000/react.js",
		on("demo") + "/_vendor/" + b.Hash[:11] + "/react.js",
		on("demo") + "/_vendor/" + b.Hash + "x/react.js",
		on("demo") + "/_vendor/react.js",
		on("demo") + "/_vendor/" + b.Hash,
		on("demo") + vendor,
		on("demo") + vendor + "wrapper.html",
		on("demo") + vendor + "README.md",
		on("demo") + vendor + "gone.js",
		on("demo") + vendor + "React.js",
		on("demo") + vendor + "react.js/",
		on("demo") + vendor + "sub/react.js",
		on("demo") + vendor + "..%2freact.js",
		on("demo") + vendor + "%2e%2e/react.js",
		on("demo") + vendor + "../manifest.json",
		on("demo") + "/a/demo" + vendor + "react.js",
		// Not an artifact host.
		"artifact://files" + vendor + "react.js",
		"artifact://" + vendor + "react.js",
		on("demo") + "0" + vendor + "react.js",
		on("demo") + ":80" + vendor + "react.js",
		on("demo") + ".example" + vendor + "react.js",
	} {
		w := get(h, http.MethodGet, url)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s: %d %q", url, w.Code, w.Body.String())
		}
		checkStandardHeaders(t, url, w, "no-cache")
	}
	if w := get(h, http.MethodPost, on("demo")+vendor+"react.js"); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
}

// Spec 09 lines 53 and 55: the page of a TSX artifact is the wrapper, at ""
// and "index.html" only.
func TestHandlerWrapper(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"report/index.tsx":      "export default () => <p/>",
		"report/INDEX.HTML":     "a stored file",
		"report/sub/index.html": "another stored file",
	} {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	b := bundle(t)
	record := Record{Title: "Q3 report", Entry: "index.tsx", TSX: true}
	h := handlerOn(Source{Items: dir, Vendor: b, Find: records(map[string]Record{"report": record, "empty": record})})
	vendor := "/_vendor/" + b.Hash + "/"
	want := strings.NewReplacer("__ART_TITLE__", "Q3 report", "__ART_ENTRY__", "./index.tsx", "__ART_TAILWIND__", "on", "./vendor/", vendor).Replace(tsxvendortest.Wrapper)
	for _, path := range []string{"", "index.html", "?v=1", "index%2Ehtml"} {
		w := get(h, http.MethodGet, on("report")+"/a/report/"+path)
		// Exactly the wrapper: a release build adds nothing to it.
		if w.Code != http.StatusOK || w.Body.String() != want {
			t.Errorf("%q: %d %q", path, w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Type") != "text/html; charset=utf-8" || w.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" ||
			w.Header().Get("Last-Modified") != "" || w.Header().Get("ETag") != "" {
			t.Errorf("%q: headers %v", path, w.Result().Header)
		}
		checkStandardHeaders(t, path, w, "no-cache")
	}
	for path, content := range map[string]string{
		"index.tsx":      "export default () => <p/>",
		"sub/":           "another stored file",
		"sub/index.html": "another stored file",
	} {
		if w := get(h, http.MethodGet, on("report")+"/a/report/"+path); w.Body.String() != content {
			t.Errorf("%q: %d %q", path, w.Code, w.Body.String())
		}
	}
	// Not special (spec 09 line 53), whatever the file system makes of it.
	if w := get(h, http.MethodGet, on("report")+"/a/report/INDEX.HTML"); w.Body.String() != "a stored file" {
		t.Errorf("INDEX.HTML: %d %q", w.Code, w.Body.String())
	}
	// The folder has to be there.
	if w := get(h, http.MethodGet, on("empty")+"/a/empty/"); w.Code != http.StatusNotFound {
		t.Errorf("no folder: %d %q", w.Code, w.Body.String())
	}
}

// docs/plan/03-gap-decisions.md G12: one pass, values escaped, the entry
// percent-encoded segment by segment.
func TestHandlerWrapperEscapes(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "ccviewer", "tsxvendor", "wrapper.html"))
	if err != nil {
		t.Fatal(err)
	}
	// The wrapper the bundle is made of.
	b := &tsxvendor.Bundle{Manifest: tsxvendor.Manifest{Hash: "0123456789ab"}, Wrapper: string(source)}
	title := `</title><script>alert("x")</script> __ART_ENTRY__ ./vendor/ & '`
	page := wrapperPage(b, Record{Title: title, Entry: `my report #1?%"<.tsx`, TSX: true})
	for _, want := range []string{
		"<title>&lt;/title&gt;&lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt; __ART_ENTRY__ ./vendor/ &amp; &#39;</title>",
		`<meta name="artifact-entry" content="./my%20report%20%231%3F%25%22%3C.tsx">`,
		`<meta name="artifact-tailwind" content="on">`,
		`<script type="module" src="/_vendor/0123456789ab/runtime.js"></script>`,
		`"react": "/_vendor/0123456789ab/react.js"`,
		`"react/jsx-runtime": "/_vendor/0123456789ab/react.js"`,
		`"react-dom": "/_vendor/0123456789ab/react.js"`,
		`"react-dom/client": "/_vendor/0123456789ab/react.js"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %s:\n%s", want, page)
		}
	}
	if got := strings.Count(page, "<script"); got != 2 {
		t.Errorf("%d scripts:\n%s", got, page)
	}
	// What is left of the prefix and the placeholders is what the title spells.
	if strings.Count(page, "./vendor/") != 1 || strings.Count(page, "__ART_") != 1 {
		t.Errorf("not filled in one pass:\n%s", page)
	}
}
