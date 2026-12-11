package server

// W7: a TSX artifact on its own http origin. Core builds the wrapper page and
// serves the vendor bundle (core/artifactfs, unchanged); what ccweb adds is the
// host they arrive on, and these tests prove that the page and everything it
// loads stay on that host, with the headers WR7 and WR17 name. The browsers'
// side (the module graph really running) is checklist C16-C17 of the user.

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"ccweb/internal/artifacthost"
)

// A title that needs escaping, and spells a placeholder of the wrapper.
const tsxTitle = `Q&A <b> "x" __ART_ENTRY__`

// reference is every value of the wrapper that can name another file: an
// attribute or an import-map entry.
var reference = regexp.MustCompile(`(?:\b(?:src|href)=|"[^"]*"\s*:\s*)"([^"]*)"`)

// wrapperReferences returns the files the page of a TSX artifact loads.
func wrapperReferences(t *testing.T, page string) []string {
	t.Helper()
	var refs []string
	for _, m := range reference.FindAllStringSubmatch(page, -1) {
		refs = append(refs, m[1])
	}
	return refs
}

// The wrapper is the page of a TSX artifact, on its own host, and names nothing
// that is not that host's own /_vendor/<hash>/.
func TestTSXWrapperReferencesOnlyItsOwnHostVendor(t *testing.T) {
	a := newArtifactRig(t)
	for _, target := range []string{"/a/tsx/", "/a/tsx/index.html"} {
		w := a.get("tsx", target, nil)
		if w.Code != 200 {
			t.Fatalf("%s: %d", target, w.Code)
		}
		if got := w.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
			t.Errorf("%s: Content-Type %q", target, got)
		}
		for name, want := range map[string]string{
			"Content-Security-Policy":      "frame-ancestors 'self' http://127.0.0.1:8123",
			"Cross-Origin-Resource-Policy": "same-origin",
			"X-Content-Type-Options":       "nosniff",
			"Referrer-Policy":              "no-referrer",
			"Cache-Control":                "no-cache",
		} {
			if got := w.Header().Get(name); got != want {
				t.Errorf("%s: %s = %q, want %q", target, name, got, want)
			}
		}
		if w.Header().Get("Set-Cookie") != "" || w.Header().Get("Last-Modified") != "" {
			t.Errorf("%s: cookie or validator on the wrapper: %v", target, w.Header())
		}
		page := bodyOf(w)

		// Nothing of the template is left, and the title was escaped, in one pass.
		for _, left := range []string{"__ART_TITLE__", "__ART_TAILWIND__", "./vendor/"} {
			if strings.Contains(page, left) {
				t.Errorf("%s: %q left in the page", target, left)
			}
		}
		if !strings.Contains(page, "<title>Q&amp;A &lt;b&gt; &#34;x&#34; __ART_ENTRY__</title>") {
			t.Errorf("%s: title not escaped as is: %s", target, page)
		}
		if !strings.Contains(page, `<meta name="artifact-entry" content="./index.tsx">`) ||
			!strings.Contains(page, `<meta name="artifact-tailwind" content="on">`) {
			t.Errorf("%s: entry or tailwind meta wrong: %s", target, page)
		}
		if strings.Contains(page, "<script>") || strings.Contains(page, "onerror") {
			t.Errorf("%s: inline script in the wrapper", target)
		}

		prefix := "/_vendor/" + a.vendor.Hash + "/"
		refs := wrapperReferences(t, page)
		var scripts int
		for _, ref := range refs {
			if !strings.HasPrefix(ref, prefix) {
				// Anything that could name another host or another path is a leak.
				if strings.HasPrefix(ref, "/") || strings.Contains(ref, ":") || strings.Contains(ref, "//") {
					t.Errorf("%s: reference %q is not under %s", target, ref, prefix)
				}
				continue
			}
			if name := ref[len(prefix):]; name == "" || strings.ContainsAny(name, "/?#") {
				t.Errorf("%s: reference %q is not a file of the bundle", target, ref)
				continue
			}
			scripts++
			// The module loads from the same host, with what a module needs.
			f := a.get("tsx", ref, nil)
			if f.Code != 200 || f.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
				t.Errorf("%s: %s: %d %q", target, ref, f.Code, f.Header().Get("Content-Type"))
			}
			if !strings.Contains(f.Header().Get("Content-Security-Policy"), "frame-ancestors") ||
				f.Header().Get("X-Content-Type-Options") != "nosniff" || f.Header().Get("Set-Cookie") != "" {
				t.Errorf("%s: %s: headers %v", target, ref, f.Header())
			}
			if f.Body.Len() == 0 {
				t.Errorf("%s: %s: empty", target, ref)
			}
		}
		// The import map (4 entries on the one React file) and the runtime module.
		if scripts < 5 {
			t.Errorf("%s: only %d vendor references in %v", target, scripts, refs)
		}
		if !strings.Contains(page, `type="module" src="`+prefix+`runtime.js"`) ||
			!strings.Contains(page, `"react": "`+prefix+`react.js"`) {
			t.Errorf("%s: the module graph does not start at this host's vendor: %s", target, page)
		}
	}
}

// The vendor bundle is the same bytes on every artifact host, from its own
// origin; only files of the manifest, under its own hash, are served there.
func TestTSXVendorOnEveryHost(t *testing.T) {
	a := newArtifactRig(t)
	prefix := "/_vendor/" + a.vendor.Hash + "/"
	var first string
	for _, id := range []string{"tsx", "alpha", "bravo"} {
		w := a.get(id, prefix+"runtime.js", nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/javascript; charset=utf-8" {
			t.Fatalf("%s: %d %q", id, w.Code, w.Header().Get("Content-Type"))
		}
		if got := w.Header().Get("Cache-Control"); got != "public, max-age=31536000, immutable" {
			t.Errorf("%s: Cache-Control %q", id, got)
		}
		if w.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" {
			t.Errorf("%s: a script of the bundle is embeddable by other origins", id)
		}
		if first == "" {
			first = bodyOf(w)
		} else if bodyOf(w) != first {
			t.Errorf("%s: another runtime.js", id)
		}
	}
	// Each manifest script is there; the template and unknown names are not.
	for _, f := range a.vendor.Files {
		want := 200
		if !strings.HasSuffix(f.Name, ".js") {
			want = 404
		}
		if w := a.get("tsx", prefix+f.Name, nil); w.Code != want {
			t.Errorf("%s: %d, want %d", f.Name, w.Code, want)
		}
	}
	for _, target := range []string{
		prefix + "nope.js", prefix, prefix + "../index.html", prefix + "%2e%2e/a/tsx/index.tsx",
		prefix + "sub/runtime.js", "/_vendor/runtime.js", "/_vendor/",
	} {
		if w := a.get("tsx", target, nil); w.Code == 200 {
			t.Errorf("%s: 200", target)
		}
	}
	// The vendor of the app host's name is nobody's.
	if w := a.do(req{host: "127.0.0.1:8123", target: prefix + "runtime.js", signIn: true}); w.Code == 200 && strings.Contains(w.Header().Get("Content-Type"), "javascript") && bodyOf(w) == first {
		t.Error("the app host serves the vendor bundle")
	}
	// WR17 on the vendor too.
	if w := a.get("tsx", prefix+"runtime.js", func(r *req) { r.header = map[string]string{"Service-Worker": "script"} }); w.Code != 403 {
		t.Errorf("Service-Worker: script on a vendor file: %d", w.Code)
	}
}

// The page of a TSX artifact is its wrapper on its own host only; its sources
// are served as text, never as a page or a script (spec 09).
func TestTSXArtifactIsServedOnItsOwnHostOnly(t *testing.T) {
	a := newArtifactRig(t)
	if w := a.get("alpha", "/a/tsx/", nil); w.Code != 404 {
		t.Errorf("tsx on alpha's host: %d", w.Code)
	}
	if w := a.get("tsx", "/a/alpha/", nil); w.Code != 404 {
		t.Errorf("alpha on tsx's host: %d", w.Code)
	}
	for _, target := range []string{"/a/tsx/index.tsx", "/a/tsx/lib/util.ts"} {
		w := a.get("tsx", target, nil)
		if w.Code != 200 || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: %d %q", target, w.Code, w.Header().Get("Content-Type"))
		}
	}
	// HEAD of the wrapper.
	if w := a.get("tsx", "/a/tsx/", func(r *req) { r.method = http.MethodHead }); w.Code != 200 || bodyOf(w) != "" {
		t.Errorf("HEAD: %d %q", w.Code, bodyOf(w))
	}
	// Another host's label for the same id is nobody's.
	if w := a.do(req{host: artifacthost.Host("h0000000000000000", port), target: "/a/tsx/"}); w.Code != 404 {
		t.Errorf("a stranger's host: %d", w.Code)
	}
	// No cookie reaches the wrapper's handler or comes back.
	w := a.get("tsx", "/a/tsx/", func(r *req) { r.signIn = true })
	if w.Header().Get("Set-Cookie") != "" {
		t.Error("a cookie was set")
	}
}
