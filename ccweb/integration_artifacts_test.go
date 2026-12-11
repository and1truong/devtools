package main

// W6: artifacts over the real wiring: upload, Inspect, Create, the artifact
// host, /open/artifact, and the rest of the Artifacts service. The server of
// startup.go runs on temp dirs; a browser's cookie and Origin are those of the
// helpers in startup_test.go.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	"devtools/core/artifacts"
	"devtools/core/store"

	"ccweb/internal/artifacthost"
)

// tree writes files (relative path to content) under dir and returns dir.
func tree(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	for name, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// hiddenName is the client's rule (frontend/src/upload.ts, core/testdata/skip-cases.json).
func hiddenName(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, ".") && lower != ".well-known"
}

// clientManifest is what the browser's upload.ts makes of a folder: hidden
// directories and node_modules are listed and not walked, a hidden file is sent
// empty.
func clientManifest(t *testing.T, dir string) (map[string]any, [][]byte) {
	t.Helper()
	var files []map[string]any
	var dirs []string
	var parts [][]byte
	var walk func(rel string)
	walk = func(rel string) {
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			p := name
			if rel != "" {
				p = rel + "/" + name
			}
			switch {
			case e.IsDir() && (hiddenName(name) || strings.EqualFold(name, "node_modules")):
				dirs = append(dirs, p)
			case e.IsDir():
				walk(p)
			case hiddenName(name):
				files = append(files, map[string]any{"path": p, "size": 0})
				parts = append(parts, nil)
			default:
				data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(p)))
				if err != nil {
					t.Fatal(err)
				}
				files = append(files, map[string]any{"path": p, "size": len(data)})
				parts = append(parts, data)
			}
		}
	}
	walk("")
	return map[string]any{"root": filepath.Base(dir), "kind": "folder", "files": files, "dirs": dirs}, parts
}

// uploadForm is the multipart body of FormData: the manifest, then one part f
// per file.
func uploadForm(t *testing.T, manifest map[string]any, parts [][]byte) (string, []byte) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.WriteField("manifest", string(raw)); err != nil {
		t.Fatal(err)
	}
	for _, data := range parts {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="f"; filename="f"`)
		p, err := w.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		p.Write(data)
	}
	w.Close()
	return w.FormDataContentType(), buf.Bytes()
}

// upload posts to /upload and returns the status and the granted path.
func (a *app) upload(manifest map[string]any, parts [][]byte) (int, string, string) {
	a.t.Helper()
	ctype, body := uploadForm(a.t, manifest, parts)
	resp, err := a.client.Post(a.base+"/upload", ctype, bytes.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	var reply struct{ Path, Error string }
	json.Unmarshal([]byte(strings.NewReplacer(`"path"`, `"Path"`, `"error"`, `"Error"`).Replace(string(out))), &reply)
	return resp.StatusCode, reply.Path, reply.Error
}

func (a *app) uploadFolder(dir string) string {
	a.t.Helper()
	m, parts := clientManifest(a.t, dir)
	code, path, msg := a.upload(m, parts)
	if code != 200 {
		a.t.Fatalf("upload of %s: %d %s", dir, code, msg)
	}
	return path
}

func (a *app) uploadFile(name string, data []byte) string {
	a.t.Helper()
	code, path, msg := a.upload(map[string]any{
		"root": name, "kind": "file", "files": []map[string]any{{"path": name, "size": len(data)}},
	}, [][]byte{data})
	if code != 200 {
		a.t.Fatalf("upload of %s: %d %s", name, code, msg)
	}
	return path
}

// direct is core's artifacts service on a data directory of its own: what an
// import by path gives, without the web in the way.
func direct(t *testing.T) *artifacts.Service {
	t.Helper()
	dir := t.TempDir()
	db, err := store.Open(context.Background(), filepath.Join(dir, "direct.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	for _, sub := range []string{"items", "staging"} {
		if err := os.MkdirAll(filepath.Join(dir, "a", sub), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return artifacts.New(db.DB(), filepath.Join(dir, "a"), nil)
}

// inspectJSON is Inspect over RPC, as the map the page reads.
func (a *app) inspect(path string) map[string]any { return a.ok("Artifacts.Inspect", []string{path}) }

// asMap round-trips v through JSON, so that RPC results and core results compare.
func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	names := make([]string, 0, len(files))
	for n := range files {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		f, err := w.Create(n)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(f, files[n])
	}
	w.Close()
	return buf.Bytes()
}

// The one-folder tree of the round trip: nested directories, a skipped
// node_modules, a hidden file and directory.
var siteFiles = map[string]string{
	"index.html":              "<title>Site</title><p>hello</p>",
	"css/main.css":            "p{color:red}",
	"pages/deep/er/page.html": "<p>page</p>",
	"node_modules/x/y.js":     "1",
	".env":                    "SECRET=1",
	".git/config":             "[core]",
	".well-known/ok.txt":      "ok",
}

// W6: what an upload gives Inspect and Create is what the same tree gives when
// it is imported by path.
func TestUploadThenInspectAndCreateMatchImportByPath(t *testing.T) {
	a := startApp(t, nil, nil)
	want := direct(t)
	ctx := context.Background()

	sources := map[string]struct {
		upload func() string // the path the upload was granted
		local  string        // the same thing on disk, for core
	}{}
	site := tree(t, filepath.Join(t.TempDir(), "site"), siteFiles)
	sources["folder"] = struct {
		upload func() string
		local  string
	}{func() string { return a.uploadFolder(site) }, site}

	zipData := zipOf(t, map[string]string{"index.html": "<p>zipped</p>", "img/a.txt": "x", ".hidden": "h"})
	zipPath := filepath.Join(t.TempDir(), "pack.zip")
	if err := os.WriteFile(zipPath, zipData, 0o600); err != nil {
		t.Fatal(err)
	}
	sources["zip"] = struct {
		upload func() string
		local  string
	}{func() string { return a.uploadFile("pack.zip", zipData) }, zipPath}

	mdPath := filepath.Join(t.TempDir(), "notes.md")
	os.WriteFile(mdPath, []byte("# Notes\n\nSome text.\n"), 0o600)
	sources["markdown"] = struct {
		upload func() string
		local  string
	}{func() string { return a.uploadFile("notes.md", []byte("# Notes\n\nSome text.\n")) }, mdPath}

	for name, src := range sources {
		granted := src.upload()
		got := a.inspect(granted)
		direct, err := want.Inspect(ctx, []string{src.local})
		if err != nil {
			t.Fatal(name, err)
		}
		wantMap := asMap(t, direct)
		for _, field := range []string{"source", "name", "kind", "entry", "files", "fileCount", "size", "notes", "title"} {
			if !reflect.DeepEqual(got[field], wantMap[field]) {
				t.Errorf("%s: Inspect %s = %v, by path %v", name, field, got[field], wantMap[field])
			}
		}

		created := a.ok("Artifacts.Create", map[string]any{"paths": []string{granted}})
		directCreated, err := want.Create(ctx, artifacts.ArtifactCreate{Paths: []string{src.local}})
		if err != nil {
			t.Fatal(name, err)
		}
		gotArtifact, wantArtifact := created["artifact"].(map[string]any), asMap(t, directCreated.Artifact)
		for _, field := range []string{"title", "kind", "entry", "source", "originName", "size", "files"} {
			if !reflect.DeepEqual(gotArtifact[field], wantArtifact[field]) {
				t.Errorf("%s: Create %s = %v, by path %v", name, field, gotArtifact[field], wantArtifact[field])
			}
		}
		if !reflect.DeepEqual(created["notes"], asMap(t, directCreated)["notes"]) {
			t.Errorf("%s: notes %v, by path %v", name, created["notes"], asMap(t, directCreated)["notes"])
		}

		// The upload is gone, and so is its grant.
		if _, err := os.Stat(granted); !os.IsNotExist(err) {
			t.Errorf("%s: the upload is still there: %v", name, err)
		}
		if msg := a.fails("Artifacts.Inspect", []string{granted}); msg != "bad path" {
			t.Errorf("%s: Inspect after Create: %q", name, msg)
		}
	}
	// The notes name what was left out (the fixtures prove the case is not empty).
	notes := asMap(t, map[string]any{"n": a.inspect(a.uploadFolder(site))["notes"]})["n"]
	joined, _ := json.Marshal(notes)
	for _, skipped := range []string{"node_modules", ".env", ".git"} {
		if !strings.Contains(string(joined), skipped) {
			t.Errorf("the notes do not name %s: %s", skipped, joined)
		}
	}
	if files := a.inspect(a.uploadFolder(site))["files"]; !reflect.DeepEqual(files, []any{".well-known/ok.txt", "css/main.css", "index.html", "pages/deep/er/page.html"}) {
		t.Errorf("files = %v", files)
	}
}

// Inspect and Create take only what an upload granted, and say what the browser's
// drop of several or no items says.
func TestInspectAndCreateRefuseWhatWasNotGranted(t *testing.T) {
	a := startApp(t, nil, nil)
	outside := tree(t, filepath.Join(t.TempDir(), "mine"), map[string]string{"index.html": "<p>x</p>"})
	for _, method := range []string{"Artifacts.Inspect", "Artifacts.Create"} {
		call := func(paths []string) string {
			if method == "Artifacts.Create" {
				return a.fails(method, map[string]any{"paths": paths})
			}
			return a.fails(method, paths)
		}
		for name, c := range map[string]struct {
			paths []string
			want  string
		}{
			"a real folder that was not uploaded": {[]string{outside}, "bad path"},
			"the user's data":                     {[]string{"/etc/passwd"}, "bad path"},
			"a relative path":                     {[]string{"site"}, "bad path"},
			"the uploads directory":               {[]string{filepath.Join(a.dirs.Data, "uploads")}, "bad path"},
			"nothing":                             {[]string{}, artifacts.ErrNothingChosen.Error()},
			"several placeholders":                {[]string{"several:1", "several:2"}, artifacts.ErrSeveralItems.Error()},
			// Several come before any grant is looked at.
			"several real paths": {[]string{outside, outside}, artifacts.ErrSeveralItems.Error()},
		} {
			if got := call(c.paths); got != c.want {
				t.Errorf("%s %s: %q, want %q", method, name, got, c.want)
			}
		}
	}
	if code, _ := a.call("Artifacts.Inspect", nil); code == 200 {
		t.Error("Inspect(null) succeeded")
	}
}

// Artifacts.Release over the wire: the upload goes at once, and a repeat or a
// path that was never an upload's is answered the same and changes nothing.
func TestArtifactsReleaseFreesAnUploadAtOnce(t *testing.T) {
	a := startApp(t, nil, nil)
	uploads := filepath.Join(a.dirs.Data, "uploads")
	first := a.uploadFile("a.md", []byte("# A\n"))
	second := a.uploadFile("b.md", []byte("# B\n"))
	if code, _ := a.call("Artifacts.Release", []string{first}); code != 200 {
		t.Fatalf("Release: %d", code)
	}
	if got := a.fails("Artifacts.Inspect", []string{first}); got != "bad path" {
		t.Errorf("Inspect of a released upload: %q", got)
	}
	if list, _ := os.ReadDir(uploads); len(list) != 1 {
		t.Errorf("uploads holds %d directories, want the one not released", len(list))
	}
	outside := tree(t, filepath.Join(t.TempDir(), "mine"), map[string]string{"index.html": "<p>x</p>"})
	for _, paths := range [][]string{{first}, {outside}, {"/etc/passwd"}, {"several:1"}, {}, {"", "x"}} {
		if code, _ := a.call("Artifacts.Release", paths); code != 200 {
			t.Errorf("Release(%v): %d, want 200 as for any path", paths, code)
		}
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("a folder that is not an upload was removed")
	}
	if got := a.inspect(second); got["title"] == nil {
		t.Errorf("the other upload was hurt: %v", got)
	}
}

// The upload endpoint refuses what the manifest rules refuse, over the wire.
func TestUploadOverTheWireRefusesTraversal(t *testing.T) {
	a := startApp(t, nil, nil)
	code, _, msg := a.upload(map[string]any{
		"root": "r", "kind": "folder", "files": []map[string]any{{"path": "../escape.html", "size": 1}},
	}, [][]byte{[]byte("x")})
	if code != 400 || !strings.Contains(msg, "unsafe path") {
		t.Errorf("%d %s", code, msg)
	}
	// Nothing was written outside the uploads directory, or inside it.
	if _, err := os.Stat(filepath.Join(a.dirs.Data, "escape.html")); !os.IsNotExist(err) {
		t.Errorf("escaped: %v", err)
	}
	if list, _ := os.ReadDir(filepath.Join(a.dirs.Data, "uploads")); len(list) != 0 {
		t.Errorf("uploads: %v", list)
	}
	// Without the cookie there is no upload at all.
	ctype, body := uploadForm(t, map[string]any{"root": "r", "kind": "folder", "files": []map[string]any{}}, nil)
	resp, err := http.Post(a.base+"/upload", ctype, bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 401 && resp.StatusCode != 403 {
		t.Errorf("no cookie: %d", resp.StatusCode)
	}
}

// artifactOf creates an artifact from a small tree and returns its id.
func (a *app) newArtifact(name string, files map[string]string) string {
	a.t.Helper()
	dir := tree(a.t, filepath.Join(a.t.TempDir(), name), files)
	created := a.ok("Artifacts.Create", map[string]any{"paths": []string{a.uploadFolder(dir)}})
	return created["artifact"].(map[string]any)["id"].(string)
}

// get requests path on the host of an artifact, on the listener of the app.
func (a *app) getHost(host, path string, header map[string]string) (*http.Response, string) {
	a.t.Helper()
	req, err := http.NewRequest(http.MethodGet, a.base+path, nil)
	if err != nil {
		a.t.Fatal(err)
	}
	req.Host = host
	for k, v := range header {
		req.Header.Set(k, v)
	}
	// No cookie and no redirects: what a frame of the artifact would send.
	resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp, string(body)
}

func TestArtifactServedOnItsOwnHostAndOpenedInATab(t *testing.T) {
	a := startApp(t, nil, nil)
	id := a.newArtifact("demo", map[string]string{"index.html": "<p>demo</p>", "docs/a b.html": "<p>doc</p>", "docs/index.html": "<p>docs index</p>"})
	other := a.newArtifact("other", map[string]string{"index.html": "<p>other</p>"})

	// AppInfo gives the address; its host is the one the server serves.
	var pageURL string
	if code, v := a.call("AppInfo.ArtifactURL", id); code != 200 {
		t.Fatalf("AppInfo.ArtifactURL: %d %v", code, v)
	} else {
		pageURL = v.(string)
	}
	u, err := url.Parse(pageURL)
	if err != nil {
		t.Fatal(err)
	}
	baseURL, _ := url.Parse(a.base)
	if u.Scheme != "http" || u.Port() != baseURL.Port() || !strings.HasSuffix(u.Hostname(), ".localhost") || u.Path != "/a/"+id+"/" {
		t.Fatalf("artifact URL %q (app %q)", pageURL, a.base)
	}
	if _, ok := artifacthost.Label(u.Hostname()); !ok {
		t.Fatalf("host %q is not an artifact host", u.Hostname())
	}
	if urls := a.ok("AppInfo.ArtifactURLs", []string{id, other}); urls[id] != pageURL || urls[other] == pageURL {
		t.Errorf("ArtifactURLs: %v", urls)
	}

	resp, body := a.getHost(u.Host, u.Path, nil)
	if resp.StatusCode != 200 || body != "<p>demo</p>" {
		t.Errorf("page: %d %q", resp.StatusCode, body)
	}
	if got := resp.Header.Get("Content-Security-Policy"); got != "frame-ancestors 'self' "+a.base {
		t.Errorf("CSP %q", got)
	}
	if resp.Header.Get("Set-Cookie") != "" {
		t.Error("a cookie")
	}
	// Another artifact's path on this host, and this one's on another host.
	if resp, _ := a.getHost(u.Host, "/a/"+other+"/", nil); resp.StatusCode != 404 {
		t.Errorf("other on this host: %d", resp.StatusCode)
	}
	otherURL := a.ok("AppInfo.ArtifactURLs", []string{other})[other].(string)
	ou, _ := url.Parse(otherURL)
	if resp, _ := a.getHost(ou.Host, u.Path, nil); resp.StatusCode != 404 {
		t.Errorf("this on other's host: %d", resp.StatusCode)
	}
	// The app's endpoints are not there.
	for _, p := range []string{"/rpc/Sessions/List", "/events", "/upload", "/open/artifact/" + id, "/"} {
		if resp, _ := a.getHost(u.Host, p, nil); resp.StatusCode != 404 {
			t.Errorf("%s on the artifact host: %d", p, resp.StatusCode)
		}
	}
	// ... and the app host does not serve the artifact.
	if resp, _ := a.getHost(baseURL.Host, "/a/"+id+"/", nil); resp.StatusCode != 401 {
		t.Errorf("artifact path on the app host without a cookie: %d", resp.StatusCode)
	}

	// /open/artifact: a redirect to the artifact's origin.
	noRedirect := func(path string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, a.base+path, nil)
		resp, err := a.client.Transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	for path, want := range map[string]string{
		"/open/artifact/" + id:                                 pageURL,
		"/open/artifact/" + id + "?file=index.html":            pageURL + "index.html",
		"/open/artifact/" + id + "?file=docs%2Fa%20b.html":     pageURL + "docs/a%20b.html",
		"/open/artifact/" + id + "?file=docs%2F":               pageURL + "docs/",
		"/open/artifact/" + id + "?file=docs%2Findex.html%23x": "",
		"/open/artifact/" + id + "?file=..%2F" + other:         "",
		"/open/artifact/" + id + "?file=%2Fetc%2Fpasswd":       "",
		"/open/artifact/" + id + "?file=nope.html":             "",
		"/open/artifact/" + id + "?file=docs":                  "", // a folder without a slash is no file
		"/open/artifact/nope":                                  "",
		"/open/artifact/" + strings.Repeat("a", 80):            "",
		"/open/artifact/trash":                                 "",
	} {
		resp := noRedirect(path)
		got := resp.Header.Get("Location")
		if want == "" && (resp.StatusCode == http.StatusSeeOther || got != "") {
			t.Errorf("%s: %d %q, want a refusal", path, resp.StatusCode, got)
		} else if want != "" && (resp.StatusCode != http.StatusSeeOther || got != want) {
			t.Errorf("%s: %d %q, want %q", path, resp.StatusCode, got, want)
		}
	}
	// The redirect's target serves the file it names.
	if resp, body := a.getHost(u.Host, "/a/"+id+"/docs/a%20b.html", nil); resp.StatusCode != 200 || body != "<p>doc</p>" {
		t.Errorf("file: %d %q", resp.StatusCode, body)
	}

	// An artifact in Trash is still served and opened (spec 09).
	a.ok("Artifacts.Trash", id)
	if resp, body := a.getHost(u.Host, u.Path, nil); resp.StatusCode != 200 || body != "<p>demo</p>" {
		t.Errorf("trashed page: %d %q", resp.StatusCode, body)
	}
	if resp := noRedirect("/open/artifact/" + id); resp.StatusCode != http.StatusSeeOther {
		t.Errorf("trashed tab: %d", resp.StatusCode)
	}
	// Deleted for good, it is gone.
	a.ok("Artifacts.Delete", id)
	if resp, _ := a.getHost(u.Host, u.Path, nil); resp.StatusCode != 404 {
		t.Errorf("deleted page: %d", resp.StatusCode)
	}
	if resp := noRedirect("/open/artifact/" + id); resp.StatusCode != 404 {
		t.Errorf("deleted tab: %d", resp.StatusCode)
	}
}

func TestArtifactsServiceMethods(t *testing.T) {
	a := startApp(t, nil, nil)
	list := a.ok("Artifacts.List")
	for _, name := range []string{"artifacts", "tags"} {
		if l, ok := list[name].([]any); !ok || l == nil || len(l) != 0 {
			t.Errorf("empty %s = %v, want []", name, list[name])
		}
	}
	if trash, ok := a.call2("Artifacts.ListTrash").([]any); !ok || trash == nil || len(trash) != 0 {
		t.Errorf("ListTrash = %v", trash)
	}

	id := a.newArtifact("My Notes", map[string]string{"index.md": "# Notes\n\nHello.\n"})
	view := a.ok("Artifacts.Get", id)
	if view["state"] != "ok" || view["artifact"].(map[string]any)["kind"] != "md" {
		t.Errorf("Get: %v", view)
	}
	if src := a.ok("Artifacts.Source", id); src["text"] != "# Notes\n\nHello.\n" || src["truncated"] != false {
		t.Errorf("Source: %v", src)
	}
	updated := a.ok("Artifacts.Update", id, map[string]any{"title": "Renamed", "tags": []string{"b", "a"}})
	if updated["title"] != "Renamed" || !reflect.DeepEqual(updated["tags"], []any{"a", "b"}) {
		t.Errorf("Update: %v", updated)
	}
	if msg := a.fails("Artifacts.Update", id, map[string]any{"title": ""}); msg != artifacts.ErrTitleRequired.Error() {
		t.Errorf("empty title: %q", msg)
	}
	if got := a.ok("Artifacts.List"); got["trashCount"] != float64(0) || len(got["artifacts"].([]any)) != 1 {
		t.Errorf("List: %v", got)
	}

	if tr := a.ok("Artifacts.Trash", id); tr["deletedAt"] == nil {
		t.Errorf("Trash: %v", tr)
	}
	if got := a.ok("Artifacts.List"); got["trashCount"] != float64(1) || len(got["artifacts"].([]any)) != 0 {
		t.Errorf("List after Trash: %v", got)
	}
	if tr := a.call2("Artifacts.ListTrash").([]any); len(tr) != 1 {
		t.Errorf("ListTrash: %v", tr)
	}
	if view := a.ok("Artifacts.Get", id); view["state"] != "trashed" {
		t.Errorf("Get trashed: %v", view)
	}
	a.ok("Artifacts.Restore", id)
	if view := a.ok("Artifacts.Get", id); view["state"] != "ok" {
		t.Errorf("Get restored: %v", view)
	}
	if msg := a.fails("Artifacts.Delete", id); msg != artifacts.ErrNotInTrash.Error() {
		t.Errorf("Delete in use: %q", msg)
	}
	a.ok("Artifacts.Trash", id)
	if code, _ := a.call("Artifacts.Delete", id); code != 200 {
		t.Errorf("Delete: %d", code)
	}
	if view := a.ok("Artifacts.Get", id); view["state"] != "not_found" {
		t.Errorf("Get deleted: %v", view)
	}
	for _, bad := range []string{"../x", "A", ""} {
		if code, _ := a.call("Artifacts.Get", bad); code == 200 {
			// not_found is a fine answer; a crash or a path is not
			if v := a.ok("Artifacts.Get", bad); v["state"] != "not_found" {
				t.Errorf("Get(%q): %v", bad, v)
			}
		}
	}
	// PickFiles and OpenWindow run in the browser, not here.
	for _, m := range []string{"Artifacts.PickFiles", "Artifacts.OpenWindow"} {
		if code, _ := a.call(m, "file"); code != 404 {
			t.Errorf("%s on the server: %d", m, code)
		}
	}
}

// call2 returns the JSON result of a call that must succeed.
func (a *app) call2(method string, args ...any) any {
	a.t.Helper()
	code, v := a.call(method, args...)
	if code != 200 {
		a.t.Fatalf("%s: %d %v", method, code, v)
	}
	return v
}

// Uploads that nothing imports are removed at the next start, and an upload
// that failed leaves nothing.
func TestUploadsDirectoryHoldsOnlyWhatIsGranted(t *testing.T) {
	a := startApp(t, nil, nil)
	uploads := filepath.Join(a.dirs.Data, "uploads")
	entries := func() int {
		n := 0
		filepath.WalkDir(uploads, func(string, fs.DirEntry, error) error { n++; return nil })
		return n - 1
	}
	a.uploadFile("a.md", []byte("# A\n"))
	if entries() == 0 {
		t.Fatal("nothing was stored")
	}
	if code, _, _ := a.upload(map[string]any{"root": "b", "kind": "folder", "files": []map[string]any{{"path": "x", "size": 9}}}, [][]byte{[]byte("short")}); code != 400 {
		t.Errorf("size mismatch: %d", code)
	}
	list, _ := os.ReadDir(uploads)
	if len(list) != 1 {
		t.Errorf("uploads holds %d directories, want the one granted", len(list))
	}
}
