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

func handlerFor(dir string) http.Handler {
	return Handler(func() (string, bool) { return dir, true })
}

func TestHandlerServesFilesOfTheItem(t *testing.T) {
	h := handlerFor(items(t))
	for url, want := range map[string][2]string{
		"artifact://files/a/demo/":             {"text/html", "<p>demo</p>"},
		"artifact://files/a/demo/index.html":   {"text/html", "<p>demo</p>"},
		"artifact://files/a/demo/?v=1":         {"text/html", "<p>demo</p>"},
		"artifact://files/a/demo/css/site.css": {"text/css", "body{}"},
		"artifact://files/a/demo/within":       {"text/plain", "inner"},
	} {
		w := get(h, http.MethodGet, url)
		if w.Code != http.StatusOK || w.Body.String() != want[1] || !strings.HasPrefix(w.Header().Get("Content-Type"), want[0]) {
			t.Errorf("%s: %d %q %q", url, w.Code, w.Header().Get("Content-Type"), w.Body.String())
		}
	}
	w := get(h, http.MethodHead, "artifact://files/a/demo/inner.txt")
	if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get("Content-Length") != "5" {
		t.Errorf("HEAD: %d %q %q", w.Code, w.Header().Get("Content-Length"), w.Body.String())
	}
}

func TestHandlerRefusesOtherMethods(t *testing.T) {
	dir := items(t)
	for _, h := range []http.Handler{handlerFor(dir), Handler(func() (string, bool) { return "", false })} {
		for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
			w := get(h, method, "artifact://files/a/demo/index.html")
			if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" || w.Body.Len() != 0 {
				t.Errorf("%s: %d %q", method, w.Code, w.Body.String())
			}
		}
	}
}

func TestHandlerBeforeStartup(t *testing.T) {
	h := Handler(func() (string, bool) { return "", false })
	if w := get(h, http.MethodGet, "artifact://files/a/demo/"); w.Code != http.StatusServiceUnavailable {
		t.Errorf("%d", w.Code)
	}
}

func TestHandlerConfinement(t *testing.T) {
	h := handlerFor(items(t))
	for _, url := range []string{
		// Traversal: plain, percent-encoded dots, encoded slashes.
		"artifact://files/a/demo/../../secret.txt",
		"artifact://files/a/demo/%2e%2e/%2e%2e/secret.txt",
		"artifact://files/a/demo/..%2f..%2fsecret.txt",
		"artifact://files/a/demo/%2e%2e%2floose.txt",
		"artifact://files/a/demo/..%2fother%2fdata.txt",
		"artifact://files/a/demo/css%2f..%2f..%2floose.txt",
		"artifact://files/a/demo/./index.html",
		"artifact://files/a/%2e%2e/secret.txt",
		"artifact://files/a/../secret.txt",
		// Absolute paths.
		"artifact://files/a/demo//etc/hosts",
		"artifact://files/a/demo/%2fetc%2fhosts",
		"artifact://files//a/demo/index.html",
		// Symlinks leading out of the item, or the item out of items.
		"artifact://files/a/demo/absolute",
		"artifact://files/a/demo/relative",
		"artifact://files/a/demo/sibling/data.txt",
		"artifact://files/a/escape/",
		"artifact://files/a/escape/index.html",
		// Not a file, or nothing there.
		"artifact://files/a/demo/css",
		"artifact://files/a/demo/css/",
		"artifact://files/a/demo/missing",
		"artifact://files/a/demo/index.html/x",
		"artifact://files/a/demo/%00",
		// Not an artifact id.
		"artifact://files/a/demo",
		"artifact://files/a/unknown/",
		"artifact://files/a/new/",
		"artifact://files/a/trash/",
		"artifact://files/a/Demo2/",
		"artifact://files/a/-demo/",
		"artifact://files/a//index.html",
		"artifact://files/a/",
		// Other paths and hosts.
		"artifact://files/",
		"artifact://files/loose.txt",
		"artifact://files/demo/index.html",
		"artifact://files/_vendor/000000000000/react.js",
		"artifact://other/a/demo/index.html",
		"artifact:///a/demo/index.html",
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
