package artifactfs

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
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
func on(id string) string { return "artifact://" + Host(id) }

func handlerFor(dir string) http.Handler {
	return Handler(func() (string, bool) { return dir, true })
}

func TestHandlerServesFilesOfTheItem(t *testing.T) {
	h := handlerFor(items(t))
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
	for _, h := range []http.Handler{handlerFor(dir), Handler(func() (string, bool) { return "", false })} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			w := get(h, method, on("demo")+"/a/demo/index.html")
			if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" || w.Body.Len() != 0 {
				t.Errorf("%s: %d %q", method, w.Code, w.Body.String())
			}
		}
	}
}

func TestHandlerBeforeStartup(t *testing.T) {
	h := Handler(func() (string, bool) { return "", false })
	if w := get(h, http.MethodGet, on("demo")+"/a/demo/"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("%d", w.Code)
	}
}

func TestHandlerConfinement(t *testing.T) {
	h := handlerFor(items(t))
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
		"artifact://x" + Host("demo") + "/a/demo/index.html",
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

// R1: "h" and 16 hex digits of the SHA-256 of the id.
func TestHandlerHost(t *testing.T) {
	// printf spike | shasum -a 256
	if got := Host("spike"); got != "h798552d3924a30ba" {
		t.Errorf("Host(spike) = %q", got)
	}
	if got := Host(strings.Repeat("a", 64)); len(got) != 17 {
		t.Errorf("%q is %d characters", got, len(got))
	}
	for id, want := range map[string]bool{
		"demo": true, "a-1": true, "a": true,
		"": false, "new": false, "trash": false, "Demo": false, "-a": false, "a-": false, "a/b": false, "a.b": false,
	} {
		if ValidID(id) != want {
			t.Errorf("ValidID(%q) = %v", id, !want)
		}
	}
}

// The other artifact is served on its own host, so a refusal on another is for
// the host alone.
func TestHandlerServesEachItemOnItsOwnHost(t *testing.T) {
	h := handlerFor(items(t))
	if w := get(h, http.MethodGet, on("other")+"/a/other/data.txt"); w.Code != http.StatusOK || w.Body.String() != secret {
		t.Errorf("%d %q", w.Code, w.Body.String())
	}
}

// MyGo sets CORS headers on the response before the handler runs, for any page
// of a handled scheme. None may reach the webview.
func TestHandlerTakesBackCORS(t *testing.T) {
	h := handlerFor(items(t))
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
