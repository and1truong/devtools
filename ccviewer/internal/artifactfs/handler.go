// Package artifactfs serves the files of artifacts on the artifact scheme, the
// only custom scheme of the app (docs/plan/04-security.md R1). Artifact script
// can request anything served here, so nothing but the files of artifacts ever
// is.
//
// This is the minimal handler of S7b: no database, no TSX wrapper, no vendor
// files (S15 adds those).
package artifactfs

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// Scheme is the custom scheme, and host the only host served on it.
	Scheme = "artifact"
	host   = "files"
)

// An artifact id (spec 09: lowercase letters and digits, hyphens inside, 1 to
// 64 characters). "new" and "trash" are pages of the app, not ids.
var idPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$`)

// wrap is replaced by the e2e build, which records the requests
// (probe_e2e.go).
var wrap = func(h http.Handler) http.Handler { return h }

// Handler serves artifact://files/a/<id>/<rest> from <items>/<id>/. items
// returns that folder, and false until startup has prepared it. It does no I/O
// before a request.
func Handler(items func() (dir string, ready bool)) http.Handler {
	return wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serve(w, r, items)
	}))
}

func serve(w http.ResponseWriter, r *http.Request, items func() (string, bool)) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	dir, ready := items()
	if !ready {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	id, name, ok := resolve(r)
	if !ok {
		http.NotFound(w, r)
		return
	}
	// os.Root refuses what leads outside it, symlinks included: the first
	// root keeps <id> inside items, the second keeps name inside <id>.
	root, err := os.OpenRoot(dir)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	item, err := root.OpenRoot(id)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer item.Close()
	// Before opening: opening a named pipe would wait for a writer.
	if info, err := item.Stat(name); err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	f, err := item.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// resolve splits the URL of a request into an artifact id and the local path of
// a file in it. An empty path is index.html.
func resolve(r *http.Request) (id, name string, ok bool) {
	if r.URL.Host != host {
		return "", "", false
	}
	// URL.Path is decoded, so an encoded "..%2f" is a ".." here.
	rest, ok := strings.CutPrefix(r.URL.Path, "/a/")
	if !ok {
		return "", "", false
	}
	id, rest, ok = strings.Cut(rest, "/")
	if !ok || !idPattern.MatchString(id) || id == "new" || id == "trash" {
		return "", "", false
	}
	if rest == "" {
		rest = "index.html"
	}
	// Refuses "..", "." and empty elements, and what the system would not
	// read as a plain relative path.
	name, err := filepath.Localize(rest)
	if err != nil {
		return "", "", false
	}
	return id, name, true
}
