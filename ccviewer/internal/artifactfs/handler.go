// Package artifactfs serves the artifact scheme, the only custom scheme of the
// app (docs/plan/04-security.md R1): the files of artifacts, the page of a TSX
// artifact and the vendor bundle that page loads (spec 09 lines 49 to 55).
// Artifact script can request anything served here, so nothing else ever is.
// Of the database only the title of an artifact shows, in its own TSX page.
//
// This package cannot import artifacts, which imports it for ValidID: the
// caller passes the database lookup in as a function.
package artifactfs

import (
	"bytes"
	"context"
	"errors"
	"html"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"ccviewer/internal/tsxvendor"
)

// Scheme is the custom scheme.
const Scheme = "artifact"

// An artifact id (spec 09: lowercase letters and digits, hyphens inside, 1 to
// 64 characters). "new" and "trash" are pages of the app, not ids.
var idPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,62}[a-z0-9])?$`)

// The form of what OriginKey.Host returns.
var hostPattern = regexp.MustCompile(`^h[0-9a-f]{16}$`)

// ValidID reports whether id can name an artifact.
func ValidID(id string) bool {
	return idPattern.MatchString(id) && id != "new" && id != "trash"
}

// Record is what the handler needs to know of an artifact.
type Record struct {
	Title string
	// Entry is the name of the entry file, as it is on disk.
	Entry string
	// TSX marks an artifact whose page is the wrapper, not a file of its own.
	TSX bool
}

// Source is what the handler serves from, once startup has prepared it.
type Source struct {
	// Items holds one folder per artifact.
	Items string
	// Find returns the record of an artifact, in use or in Trash: both are
	// served (spec 09 line 95). It reports false when there is none.
	Find func(ctx context.Context, id string) (Record, bool, error)
	// Vendor is the TSX vendor bundle that passed the startup check.
	Vendor *tsxvendor.Bundle
	// Key makes the host each artifact is served on.
	Key OriginKey
}

// wrap and tsxPage are replaced by the e2e build (probe_e2e.go), which records
// the requests and adds a reporting script to the TSX page.
var (
	wrap    = func(h http.Handler, _ func() (Source, bool)) http.Handler { return h }
	tsxPage = func(page string) string { return page }
)

// Handler serves
//
//	artifact://<Key.Host(id)>/a/<id>/<rest>
//	artifact://<any such host>/_vendor/<hash>/<name>
//
// source returns false until startup is done. The handler does no I/O before a
// request.
func Handler(source func() (Source, bool)) http.Handler {
	return wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serve(w, r, source)
	}), source)
}

func serve(w http.ResponseWriter, r *http.Request, source func() (Source, bool)) {
	header := w.Header()
	// MyGo has already granted CORS to any page of a handled scheme (M5), other
	// artifacts included: take it back, or the origins would separate nothing.
	// A page reads its own origin without it. This does not undo the answer
	// MyGo gives to a preflight by itself; the response to the request that
	// follows is what the webview then refuses.
	header.Del("Access-Control-Allow-Origin")
	header.Del("Access-Control-Expose-Headers")
	// On every response (spec 09 line 53). No X-Frame-Options and no
	// Content-Security-Policy: the app frames these pages, which run as web
	// pages do.
	header.Set("Cache-Control", "no-cache")
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "no-referrer")
	// R12: keeps pages of other origins from loading this as a script, a
	// stylesheet and the like, in a webview that enforces it. WKWebView does not
	// on this scheme (probe P18, docs/plan/08-risks.md K18): there only the
	// secrecy of the hosts stands in the way. serveFile takes it off images.
	header.Set("Cross-Origin-Resource-Policy", "same-origin")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		header.Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	src, ready := source()
	if !ready {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	// URL.Path is decoded, so an encoded "..%2f" is a ".." here.
	if rest, ok := strings.CutPrefix(r.URL.Path, "/_vendor/"); ok {
		serveVendor(w, r, src.Vendor, rest)
		return
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, "/a/"); ok {
		serveArtifact(w, r, src, rest)
		return
	}
	http.NotFound(w, r)
}

// serveArtifact serves <id>/<rest> of the path after /a/.
func serveArtifact(w http.ResponseWriter, r *http.Request, src Source, path string) {
	id, rest, ok := strings.Cut(path, "/")
	// An artifact is served on its own host only. Checked before the database
	// or the disk is asked.
	if !ok || !ValidID(id) || r.URL.Host != src.Key.Host(id) {
		http.NotFound(w, r)
		return
	}
	record, found, err := src.Find(r.Context(), id)
	if err != nil {
		log.Printf("artifact %s: %v", id, err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	if !found {
		http.NotFound(w, r)
		return
	}
	// os.Root refuses what leads outside it, symlinks included: the first
	// root keeps <id> inside items, the second keeps the file inside <id>.
	root, err := os.OpenRoot(src.Items)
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

	// Exactly these two (spec 09 line 53).
	if record.TSX && (rest == "" || rest == "index.html") {
		serveWrapper(w, r, src.Vendor, record)
		return
	}
	switch {
	case rest == "":
		rest = record.Entry
	case strings.HasSuffix(rest, "/"):
		rest += "index.html"
	}
	// Refuses "..", "." and empty elements, and what the system would not
	// read as a plain relative path.
	name, err := filepath.Localize(rest)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, item, name)
}

// serveFile serves a regular file of an artifact, with ranges and conditions.
func serveFile(w http.ResponseWriter, r *http.Request, item *os.Root, name string) {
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
	contentType, err := typeOf(info.Name(), f)
	if err != nil {
		log.Printf("reading a file of an artifact: %v", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", contentType)
	// R12: the app's own page shows the images of artifacts, from another
	// origin.
	if strings.HasPrefix(contentType, "image/") {
		w.Header().Del("Cross-Origin-Resource-Policy")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

// typeOf is the content type of a file: by its extension, else by its content.
// Sources are text, never a page or a script (spec 09 line 53).
func typeOf(name string, f io.ReadSeeker) (string, error) {
	extension := strings.ToLower(filepath.Ext(name))
	switch extension {
	case ".md", ".tsx", ".ts", ".jsx":
		return "text/plain; charset=utf-8", nil
	}
	if byName := mime.TypeByExtension(extension); byName != "" {
		return byName, nil
	}
	var head [512]byte
	n, err := io.ReadFull(f, head[:])
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	return http.DetectContentType(head[:n]), nil
}

// serveWrapper serves the page of a TSX artifact. It has no validator, so it
// always shows the current title and vendor bundle.
func serveWrapper(w http.ResponseWriter, r *http.Request, vendor *tsxvendor.Bundle, record Record) {
	page := tsxPage(wrapperPage(vendor, record))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	http.ServeContent(w, r, "", time.Time{}, strings.NewReader(page))
}

// wrapperPage fills the wrapper for one artifact (spec 09 line 55,
// docs/plan/03-gap-decisions.md G12). In one pass: nothing put in is read
// again, so a title may spell a placeholder or the vendor prefix.
func wrapperPage(vendor *tsxvendor.Bundle, record Record) string {
	segments := strings.Split(record.Entry, "/")
	for i, segment := range segments {
		segments[i] = url.PathEscape(segment)
	}
	return strings.NewReplacer(
		tsxvendor.PlaceholderTitle, html.EscapeString(record.Title),
		tsxvendor.PlaceholderEntry, html.EscapeString("./"+strings.Join(segments, "/")),
		tsxvendor.PlaceholderTailwind, "on",
		tsxvendor.VendorPrefix, "/_vendor/"+vendor.Hash+"/",
	).Replace(vendor.Wrapper)
}

// serveVendor serves <hash>/<name> of the path after /_vendor/, from the bundle
// built into the program: the scripts its manifest lists, and the manifest.
// Every artifact loads them from its own origin.
func serveVendor(w http.ResponseWriter, r *http.Request, vendor *tsxvendor.Bundle, path string) {
	hash, name, ok := strings.Cut(path, "/")
	if !ok || hash != vendor.Hash || !hostPattern.MatchString(r.URL.Host) {
		http.NotFound(w, r)
		return
	}
	var contentType string
	switch {
	case name == "manifest.json":
		contentType = "application/json"
	case strings.HasSuffix(name, ".js") &&
		slices.ContainsFunc(vendor.Files, func(f tsxvendor.File) bool { return f.Name == name }):
		contentType = "text/javascript; charset=utf-8"
	default:
		http.NotFound(w, r)
		return
	}
	data, err := fs.ReadFile(vendor.FS, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", contentType)
	// The address changes with the content.
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}
