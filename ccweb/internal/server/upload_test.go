package server

import (
	"bytes"
	"encoding/json"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"devtools/core/appcore"
)

// uploadRig is a server with real uploads over a temp directory.
type uploadRig struct {
	*rig
	dir    string
	grants *appcore.PathGrants
	up     *Uploads
	mu     sync.Mutex
	clock  time.Time
}

func newUploadRig(t *testing.T) *uploadRig {
	t.Helper()
	g := newRig(t)
	u := &uploadRig{rig: g, dir: filepath.Join(t.TempDir(), "uploads"), grants: &appcore.PathGrants{}, clock: time.Unix(1_000_000, 0)}
	if err := os.Mkdir(u.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	u.up = NewUploads(u.dir, u.grants, func() time.Time {
		u.mu.Lock()
		defer u.mu.Unlock()
		return u.clock
	})
	g.s.cfg.Uploads = u.up
	return u
}

func (u *uploadRig) advance(d time.Duration) {
	u.mu.Lock()
	u.clock = u.clock.Add(d)
	u.mu.Unlock()
}

// entries are the directories of the uploads directory.
func (u *uploadRig) entries(t *testing.T) []string {
	t.Helper()
	list, err := os.ReadDir(u.dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range list {
		names = append(names, e.Name())
	}
	return names
}

// body is an upload as a browser's FormData makes it.
type body struct {
	manifest string
	files    [][]byte
	// parts replaces the whole list of parts when set: name, content.
	parts [][2]string
}

func (b body) encode(t *testing.T) (string, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	add := func(name, content string, filename string) {
		h := textproto.MIMEHeader{}
		disp := `form-data; name="` + name + `"`
		if filename != "" {
			disp += `; filename="` + filename + `"`
		}
		h.Set("Content-Disposition", disp)
		p, err := w.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(p, content)
	}
	if b.parts != nil {
		for _, p := range b.parts {
			add(p[0], p[1], "")
		}
	} else {
		add("manifest", b.manifest, "")
		for _, f := range b.files {
			add("f", string(f), "f")
		}
	}
	w.Close()
	return w.FormDataContentType(), &buf
}

func (u *uploadRig) post(t *testing.T, b body) (int, map[string]string) {
	t.Helper()
	ctype, buf := b.encode(t)
	return u.postRaw(t, ctype, buf)
}

func (u *uploadRig) postRaw(t *testing.T, ctype string, buf io.Reader) (int, map[string]string) {
	t.Helper()
	hr := httptest.NewRequest(http.MethodPost, "/upload", buf)
	hr.Host = appHost
	hr.Header.Set("Origin", "http://"+appHost)
	hr.Header.Set("Content-Type", ctype)
	hr.AddCookie(&http.Cookie{Name: CookieName(port), Value: u.secrets.cookie})
	w := httptest.NewRecorder()
	u.s.ServeHTTP(w, hr)
	var reply map[string]string
	json.Unmarshal(w.Body.Bytes(), &reply)
	return w.Code, reply
}

func manifestJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type m = map[string]any

func fileEntry(path string, size int) m { return m{"path": path, "size": size} }

func TestUploadFolderRoundTrip(t *testing.T) {
	u := newUploadRig(t)
	files := [][]byte{[]byte("<h1>hi</h1>"), []byte("body{}"), []byte(""), []byte("é ünï")}
	code, reply := u.post(t, body{
		manifest: manifestJSON(t, m{
			"root": "site", "kind": "folder",
			"files": []m{fileEntry("index.html", 11), fileEntry("css/a/b/style.css", 6), fileEntry(".env", 0), fileEntry("é/ü.txt", len(files[3]))},
			"dirs":  []string{"node_modules", "css/.cache"},
		}),
		files: files,
	})
	if code != 200 || reply["path"] == "" {
		t.Fatalf("%d %v", code, reply)
	}
	root := reply["path"]
	if filepath.Dir(filepath.Dir(root)) != u.dir || filepath.Base(root) != "site" {
		t.Errorf("path %s is not <uploads>/<random>/site", root)
	}
	for rel, want := range map[string]string{"index.html": "<h1>hi</h1>", "css/a/b/style.css": "body{}", ".env": "", "é/ü.txt": "é ünï"} {
		got, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || string(got) != want {
			t.Errorf("%s: %q, %v", rel, got, err)
		}
	}
	// The listed directories are there and empty.
	for _, d := range []string{"node_modules", "css/.cache"} {
		list, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(d)))
		if err != nil || len(list) != 0 {
			t.Errorf("%s: %v %v", d, list, err)
		}
	}
	// 0700 and 0600 all the way down.
	filepath.WalkDir(filepath.Dir(root), func(p string, d fs.DirEntry, err error) error {
		info, _ := d.Info()
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = 0o700
		}
		if info.Mode().Perm() != want {
			t.Errorf("%s: %v, want %v", p, info.Mode().Perm(), want)
		}
		return nil
	})
	// Granted once the upload is whole.
	if _, err := u.grants.Check([]string{root}); err != nil {
		t.Errorf("not granted: %v", err)
	}
	// Release removes the directory and the grant.
	u.up.Release([]string{root})
	if _, err := u.grants.Check([]string{root}); err == nil {
		t.Error("still granted")
	}
	if got := u.entries(t); len(got) != 0 {
		t.Errorf("left: %v", got)
	}
}

func TestUploadSingleFile(t *testing.T) {
	u := newUploadRig(t)
	code, reply := u.post(t, body{
		manifest: manifestJSON(t, m{"root": "page.html", "kind": "file", "files": []m{fileEntry("page.html", 3)}}),
		files:    [][]byte{[]byte("abc")},
	})
	if code != 200 {
		t.Fatalf("%d %v", code, reply)
	}
	if b, err := os.ReadFile(reply["path"]); err != nil || string(b) != "abc" {
		t.Errorf("%q %v", b, err)
	}
	if filepath.Base(reply["path"]) != "page.html" {
		t.Errorf("path %s", reply["path"])
	}
}

func TestUploadEmptyFolder(t *testing.T) {
	u := newUploadRig(t)
	code, reply := u.post(t, body{manifest: manifestJSON(t, m{"root": "empty", "kind": "folder", "files": []m{}, "dirs": nil})})
	if code != 200 {
		t.Fatalf("%d %v", code, reply)
	}
	if info, err := os.Stat(reply["path"]); err != nil || !info.IsDir() {
		t.Errorf("%v %v", info, err)
	}
}

// WR11: every rule of the manifest, each refused before a byte is written.
func TestUploadManifestRules(t *testing.T) {
	long := func(n int) string { return strings.Repeat("a", n) }
	many := func(n int) []m {
		list := make([]m, n)
		for i := range list {
			list[i] = fileEntry("f"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+strings.Repeat("-", i/26%5)+string(rune('A'+i/130%26))+string(rune('0'+i/3380)), 0)
		}
		return list
	}
	paths := func(n int) []string {
		var list []string
		for i := range n {
			list = append(list, "d"+strings.Repeat("y", i%5)+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676%26)))
		}
		return list
	}
	segments := func(n int) string {
		s := make([]string, n)
		for i := range s {
			s[i] = "s"
		}
		return strings.Join(s, "/")
	}
	folder := func(files []m, dirs []string) m {
		return m{"root": "r", "kind": "folder", "files": files, "dirs": dirs}
	}
	for _, c := range []struct {
		name   string
		m      any
		raw    string
		status int
		text   string
	}{
		{"not JSON", nil, "{", 400, "manifest"},
		{"trailing data", nil, `{"root":"r","kind":"folder","files":[]} {}`, 400, "manifest"},
		{"unknown field", nil, `{"root":"r","kind":"folder","files":[],"x":1}`, 400, "manifest"},
		{"invalid UTF-8", nil, "{\"root\":\"r\xff\",\"kind\":\"folder\",\"files\":[]}", 400, "UTF-8"},
		{"unknown kind", m{"root": "r", "kind": "zip", "files": []m{}}, "", 400, "manifest"},
		{"root empty", m{"root": "", "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"root with a slash", m{"root": "a/b", "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"root ..", m{"root": "..", "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"root .", m{"root": ".", "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"root backslash", m{"root": `a\b`, "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"root NUL", m{"root": "a\x00b", "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"root control", m{"root": "a\nb", "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"root too long", m{"root": long(256), "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"file kind with two files", m{"root": "a.html", "kind": "file", "files": []m{fileEntry("a.html", 0), fileEntry("b.html", 0)}}, "", 400, "exactly one file"},
		{"file kind named otherwise", m{"root": "a.html", "kind": "file", "files": []m{fileEntry("b.html", 0)}}, "", 400, "exactly one file"},
		{"file kind with dirs", m{"root": "a.html", "kind": "file", "files": []m{fileEntry("a.html", 0)}, "dirs": []string{"x"}}, "", 400, "exactly one file"},
		{"path ..", folder([]m{fileEntry("../x", 0)}, nil), "", 400, "unsafe path"},
		{"path inner ..", folder([]m{fileEntry("a/../x", 0)}, nil), "", 400, "unsafe path"},
		{"path absolute", folder([]m{fileEntry("/etc/passwd", 0)}, nil), "", 400, "unsafe path"},
		{"path trailing slash", folder([]m{fileEntry("a/", 0)}, nil), "", 400, "unsafe path"},
		{"path empty segment", folder([]m{fileEntry("a//b", 0)}, nil), "", 400, "unsafe path"},
		{"path dot segment", folder([]m{fileEntry("a/./b", 0)}, nil), "", 400, "unsafe path"},
		{"path empty", folder([]m{fileEntry("", 0)}, nil), "", 400, "unsafe path"},
		{"path backslash", folder([]m{fileEntry(`a\b`, 0)}, nil), "", 400, "unsafe path"},
		{"path NUL", folder([]m{fileEntry("a\x00", 0)}, nil), "", 400, "unsafe path"},
		{"path control", folder([]m{fileEntry("a\tb", 0)}, nil), "", 400, "unsafe path"},
		{"path C1 control", folder([]m{fileEntry("a\u0085b", 0)}, nil), "", 400, "unsafe path"},
		{"path bidi override", folder([]m{fileEntry("evil\u202Efdp.exe", 0)}, nil), "", 400, "unsafe path"},
		{"path bidi isolate", folder([]m{fileEntry("a\u2066b", 0)}, nil), "", 400, "unsafe path"},
		{"path zero-width space", folder([]m{fileEntry("a\u200Bb", 0)}, nil), "", 400, "unsafe path"},
		{"path zero-width joiner", folder([]m{fileEntry("a\u200Db", 0)}, nil), "", 400, "unsafe path"},
		{"path BOM", folder([]m{fileEntry("\uFEFFa", 0)}, nil), "", 400, "unsafe path"},
		{"path soft hyphen", folder([]m{fileEntry("a\u00ADb", 0)}, nil), "", 400, "unsafe path"},
		{"dir format char", folder(nil, []string{"a\u202Eb"}), "", 400, "unsafe path"},
		{"root format char", m{"root": "a\u200Bb", "kind": "folder", "files": []m{}}, "", 400, "unsafe path"},
		{"segment too long", folder([]m{fileEntry(long(256), 0)}, nil), "", 400, "unsafe path"},
		{"too many segments", folder([]m{fileEntry(segments(65), 0)}, nil), "", 400, "unsafe path"},
		{"path too long", folder([]m{fileEntry(strings.Repeat(long(200)+"/", 21)+"x", 0)}, nil), "", 400, "unsafe path"},
		{"dir ..", folder(nil, []string{".."}), "", 400, "unsafe path"},
		{"dir absolute", folder(nil, []string{"/x"}), "", 400, "unsafe path"},
		{"duplicate file", folder([]m{fileEntry("a", 0), fileEntry("a", 0)}, nil), "", 400, "duplicate path"},
		{"file is also a directory", folder([]m{fileEntry("a/b", 0), fileEntry("a", 0)}, nil), "", 400, "duplicate path"},
		{"file under a file", folder([]m{fileEntry("a", 0), fileEntry("a/b", 0)}, nil), "", 400, "duplicate path"},
		{"dir that is a file", folder([]m{fileEntry("a", 0)}, []string{"a"}), "", 400, "duplicate path"},
		{"dir under a file", folder([]m{fileEntry("a", 0)}, []string{"a/b"}), "", 400, "duplicate path"},
		{"duplicate dir", folder(nil, []string{"a", "a"}), "", 400, "duplicate path"},
		{"negative size", folder([]m{fileEntry("a", -1)}, nil), "", 413, "too large"},
		{"one file over 200 MiB", folder([]m{fileEntry("a", 200<<20+1)}, nil), "", 413, "too large"},
		{"total over 200 MiB", folder([]m{fileEntry("a", 100<<20), fileEntry("b", 100<<20), fileEntry("c", 1)}, nil), "", 413, "too large"},
		{"2001 files", folder(many(2001), nil), "", 413, "too many files"},
		{"2001 dirs", folder(nil, paths(2001)), "", 413, "too many files"},
	} {
		raw := c.raw
		if raw == "" {
			raw = manifestJSON(t, c.m)
		}
		code, reply := u0(t).post(t, body{manifest: raw})
		if code != c.status || !strings.Contains(reply["error"], c.text) {
			t.Errorf("%s: %d %v, want %d %q", c.name, code, reply, c.status, c.text)
		}
	}
}

// u0 is a fresh rig that also checks that nothing was left behind.
func u0(t *testing.T) *uploadRig {
	t.Helper()
	u := newUploadRig(t)
	t.Cleanup(func() {
		if got := u.entries(t); len(got) != 0 {
			t.Errorf("an upload left %v behind", got)
		}
	})
	return u
}

func TestUploadAtTheLimitsIsAccepted(t *testing.T) {
	u := newUploadRig(t)
	files := make([]m, 2000)
	parts := make([][]byte, 2000)
	for i := range files {
		files[i] = fileEntry(strings.Repeat("d/", i%60)+"f"+strings.Repeat("0", 4-len(itoa(i)))+itoa(i), 0)
		parts[i] = nil
	}
	// A name of 255 bytes and a path of 64 segments are accepted too.
	deep := strings.TrimSuffix(strings.Repeat("s/", 64), "/")
	files[0] = fileEntry(deep, 0)
	files[1] = fileEntry(strings.Repeat("n", 255), 0)
	code, reply := u.post(t, body{manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": files}), files: parts})
	if code != 200 {
		t.Fatalf("%d %v", code, reply)
	}
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}

// WR11: each file part has exactly its declared size.
func TestUploadSizeMismatch(t *testing.T) {
	for name, c := range map[string]struct {
		declared int
		sent     string
	}{
		"longer":  {3, "abcd"},
		"shorter": {3, "ab"},
		"empty":   {3, ""},
		"extra":   {0, "x"},
	} {
		u := u0(t)
		code, reply := u.post(t, body{
			manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", c.declared)}}),
			files:    [][]byte{[]byte(c.sent)},
		})
		if code != 400 || !strings.Contains(reply["error"], "size") {
			t.Errorf("%s: %d %v", name, code, reply)
		}
	}
}

func TestUploadPartsOutOfShape(t *testing.T) {
	good := manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", 1)}})
	for name, c := range map[string]struct {
		parts [][2]string
		text  string
	}{
		"no parts":             {[][2]string{}, "cut off"},
		"manifest not first":   {[][2]string{{"f", "x"}, {"manifest", good}}, "manifest comes first"},
		"wrong file part name": {[][2]string{{"manifest", good}, {"file", "x"}}, "named f"},
		"fewer files":          {[][2]string{{"manifest", good}}, "fewer files"},
		"more files":           {[][2]string{{"manifest", good}, {"f", "x"}, {"f", "y"}}, "more files"},
		"second manifest":      {[][2]string{{"manifest", good}, {"manifest", good}}, "named f"},
	} {
		u := u0(t)
		code, reply := u.post(t, body{parts: c.parts})
		if code != 400 || !strings.Contains(reply["error"], c.text) {
			t.Errorf("%s: %d %v, want %q", name, code, reply, c.text)
		}
	}
}

func TestUploadTruncatedBody(t *testing.T) {
	u := u0(t)
	ctype, buf := body{
		manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", 5000)}}),
		files:    [][]byte{bytes.Repeat([]byte("x"), 5000)},
	}.encode(t)
	cut := buf.Bytes()[:buf.Len()-2500]
	code, reply := u.postRaw(t, ctype, bytes.NewReader(cut))
	if code != 400 || !strings.Contains(reply["error"], "cut off") {
		t.Errorf("%d %v", code, reply)
	}
}

func TestUploadNotMultipart(t *testing.T) {
	u := u0(t)
	hr := httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader("x"))
	hr.Host = appHost
	hr.Header.Set("Origin", "http://"+appHost)
	hr.Header.Set("Content-Type", "multipart/form-data") // no boundary
	hr.AddCookie(&http.Cookie{Name: CookieName(port), Value: u.secrets.cookie})
	w := httptest.NewRecorder()
	u.s.ServeHTTP(w, hr)
	if w.Code != 400 {
		t.Errorf("%d %s", w.Code, w.Body.String())
	}
	for _, ctype := range []string{"application/json", "text/plain", "application/x-www-form-urlencoded"} {
		if code, _ := u.postRaw(t, ctype, strings.NewReader("x")); code != 415 {
			t.Errorf("%s: %d", ctype, code)
		}
	}
}

// WR11: the body is bounded.
func TestUploadBodyLimit(t *testing.T) {
	old := maxUploadBody
	maxUploadBody = 4096
	t.Cleanup(func() { maxUploadBody = old })
	u := u0(t)
	code, reply := u.post(t, body{
		manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", 100), fileEntry("b", 100)}}),
		files:    [][]byte{bytes.Repeat([]byte("x"), 100), bytes.Repeat([]byte("x"), 100)},
	})
	if code != 200 {
		t.Fatalf("under the limit: %d %v", code, reply)
	}
	u.up.Release([]string{reply["path"]})
	big := bytes.Repeat([]byte("x"), 8000)
	code, reply = u.post(t, body{
		manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", len(big))}}),
		files:    [][]byte{big},
	})
	if code != 413 || !strings.Contains(reply["error"], "too large") {
		t.Errorf("over the limit: %d %v", code, reply)
	}
}

// A manifest of 2000 files and 2000 directories, each path of 4096 bytes, is the
// largest a valid one can be: the manifest cap holds it, and the body cap holds
// it with 200 MiB of files.
func TestUploadManifestAtItsLargestFits(t *testing.T) {
	u := u0(t)
	prefix := strings.TrimSuffix(strings.Repeat(strings.Repeat("x", 255)+"/", 15), "/") + "/"
	// The last segment is 255 bytes: paths of 4095 bytes.
	pad := strings.Repeat("y", maxSegmentBytes)
	name := func(kind string, i int) string {
		id := kind + itoa(i)
		return prefix + pad[:len(pad)-len(id)] + id
	}
	files := make([]m, maxUploadFiles)
	parts := make([][]byte, maxUploadFiles)
	for i := range files {
		files[i] = fileEntry(name("f", i), 0)
	}
	dirs := make([]string, maxUploadDirs)
	for i := range dirs {
		dirs[i] = name("d", i)
	}
	raw := manifestJSON(t, m{"root": "r", "kind": "folder", "files": files, "dirs": dirs})
	if len(raw) > maxManifest {
		t.Fatalf("the largest valid manifest is %d bytes, maxManifest is %d", len(raw), maxManifest)
	}
	if len(raw) < maxManifest*9/10 {
		t.Fatalf("the manifest is %d bytes: the test no longer reaches the limit %d", len(raw), maxManifest)
	}
	code, reply := u.post(t, body{manifest: raw, files: parts})
	if code != 200 {
		t.Fatalf("%d %v", code, reply)
	}
	u.up.Release([]string{reply["path"]})
}

// The body cap leaves room for the files at their limit, the manifest at its
// limit and the framing of the parts, and nothing else.
func TestUploadLimitsAreConsistent(t *testing.T) {
	if maxUploadBody < maxUploadBytes+maxManifest+maxUploadFiles*maxPartOverhead {
		t.Errorf("maxUploadBody %d is below the sum of the parts' limits", maxUploadBody)
	}
	if maxUploadBody > maxUploadBytes+maxManifest+(maxUploadFiles+1)*maxPartOverhead {
		t.Errorf("maxUploadBody %d is above the sum of the parts' limits", maxUploadBody)
	}
	if maxManifest < (maxUploadFiles+maxUploadDirs)*maxPathBytes {
		t.Errorf("maxManifest %d cannot hold the longest paths", maxManifest)
	}
}

func TestUploadManifestTooLarge(t *testing.T) {
	u := u0(t)
	huge := `{"root":"r","kind":"folder","files":[],"dirs":["` + strings.Repeat("a", maxManifest) + `"]}`
	code, reply := u.post(t, body{manifest: huge})
	if code != 400 || !strings.Contains(reply["error"], "too large") {
		t.Errorf("%d %v", code, reply)
	}
}

// WR11: the grant comes only after the whole upload succeeded.
func TestUploadGrantsOnlyWhenWhole(t *testing.T) {
	u := newUploadRig(t)
	good := manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", 1), fileEntry("b", 1)}})
	// The second file fails.
	code, _ := u.post(t, body{manifest: good, files: [][]byte{[]byte("x"), []byte("xx")}})
	if code != 400 {
		t.Fatalf("%d", code)
	}
	if got := u.entries(t); len(got) != 0 {
		t.Errorf("a failed upload left %v", got)
	}
	// Whatever path it might have had is not granted.
	for _, p := range []string{filepath.Join(u.dir, "r"), u.dir} {
		if _, err := u.grants.Check([]string{p}); err == nil {
			t.Errorf("%s is granted", p)
		}
	}
	code, reply := u.post(t, body{manifest: good, files: [][]byte{[]byte("x"), []byte("y")}})
	if code != 200 {
		t.Fatalf("%d", code)
	}
	if _, err := u.grants.Check([]string{reply["path"]}); err != nil {
		t.Errorf("not granted: %v", err)
	}
	// What was not handed out is not granted: the directory above it, a file in it.
	for _, p := range []string{filepath.Dir(reply["path"]), filepath.Join(reply["path"], "a")} {
		if _, err := u.grants.Check([]string{p}); err == nil {
			t.Errorf("%s is granted", p)
		}
	}
}

// WR11: at most four upload directories; the oldest goes first, with its grant.
func TestUploadKeepsFourAndDropsTheOldest(t *testing.T) {
	u := newUploadRig(t)
	var paths []string
	for i := range 6 {
		code, reply := u.post(t, body{
			manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", 1)}}),
			files:    [][]byte{[]byte(string(rune('a' + i)))},
		})
		if code != 200 {
			t.Fatalf("upload %d: %d %v", i, code, reply)
		}
		paths = append(paths, reply["path"])
		u.advance(uploadGrace)
		if n := len(u.entries(t)); n > maxKeptUploads {
			t.Fatalf("after %d uploads there are %d directories", i+1, n)
		}
	}
	if got := u.up.Count(); got != maxKeptUploads {
		t.Errorf("Count = %d", got)
	}
	for i, p := range paths {
		_, err := u.grants.Check([]string{p})
		_, statErr := os.Stat(p)
		kept := i >= 2
		if (err == nil) != kept || (statErr == nil) != kept {
			t.Errorf("upload %d: granted=%v exists=%v, want both %v", i, err == nil, statErr == nil, kept)
		}
	}
}

// stalled starts an upload whose body stops after the manifest and returns what
// ends it: finish completes it (one file of one byte), abort cuts it off.
func (u *uploadRig) stalled(t *testing.T) (finish func(), abort func()) {
	t.Helper()
	before := u.up.Count()
	pr, pw := io.Pipe()
	w := multipart.NewWriter(pw)
	done := make(chan struct{})
	go func() {
		defer close(done)
		u.postRaw(t, w.FormDataContentType(), pr)
	}()
	// The manifest ends where the next part begins, so that part's header is sent
	// too; its one byte is not, until finish.
	filePart := make(chan io.Writer, 1)
	go func() {
		mp, _ := w.CreateFormField("manifest")
		io.WriteString(mp, manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", 1)}}))
		hdr := textproto.MIMEHeader{}
		hdr.Set("Content-Disposition", `form-data; name="f"; filename="f"`)
		fp, _ := w.CreatePart(hdr)
		filePart <- fp
	}()
	deadline := time.Now().Add(5 * time.Second)
	for u.up.Count() == before {
		if time.Now().After(deadline) {
			t.Fatal("the upload never began")
		}
		time.Sleep(time.Millisecond)
	}
	return func() {
			io.WriteString(<-filePart, "x")
			w.Close()
			pw.Close()
			<-done
		}, func() {
			pw.CloseWithError(io.ErrUnexpectedEOF)
			<-done
		}
}

func (u *uploadRig) putOne(t *testing.T) (int, map[string]string) {
	t.Helper()
	return u.post(t, body{manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{}})})
}

// An upload still being written is never dropped to make room, and a whole one
// the browser has only just received is not either: the new upload is refused
// instead.
func TestUploadNeverEvictsRunningOrRecentOnes(t *testing.T) {
	u := newUploadRig(t)
	finish, abort := u.stalled(t)
	defer abort()
	var paths []string
	for i := range maxKeptUploads - 1 {
		code, reply := u.putOne(t)
		if code != 200 {
			t.Fatalf("upload %d: %d %v", i, code, reply)
		}
		paths = append(paths, reply["path"])
	}
	// Full: one running, three received a moment ago.
	code, reply := u.putOne(t)
	if code != http.StatusTooManyRequests || !strings.Contains(reply["error"], "Too many uploads") {
		t.Fatalf("a fifth at once: %d %v", code, reply)
	}
	for _, p := range paths {
		if _, err := u.grants.Check([]string{p}); err != nil {
			t.Errorf("a recent upload lost its grant: %v", err)
		}
		if _, err := os.Stat(p); err != nil {
			t.Errorf("a recent upload was removed: %v", err)
		}
	}
	if got := u.up.Count(); got != maxKeptUploads {
		t.Errorf("Count = %d", got)
	}
	// Once they have waited, the oldest of them gives way, never the running one.
	u.advance(uploadGrace)
	code, reply = u.putOne(t)
	if code != 200 {
		t.Fatalf("after the grace: %d %v", code, reply)
	}
	if _, err := os.Stat(paths[0]); err == nil {
		t.Error("the oldest whole upload was kept")
	}
	if _, err := u.grants.Check([]string{paths[0]}); err == nil {
		t.Error("the oldest whole upload is still granted")
	}
	finish()
	if got := u.up.Count(); got != maxKeptUploads {
		t.Errorf("the running upload was dropped: Count = %d", got)
	}
}

// Four running uploads leave no place: a fifth is refused and none is hurt.
func TestUploadRefusedWhenAllPlacesAreRunning(t *testing.T) {
	u := newUploadRig(t)
	var aborts []func()
	for range maxKeptUploads {
		_, abort := u.stalled(t)
		aborts = append(aborts, abort)
	}
	u.advance(uploadGrace)
	if code, reply := u.putOne(t); code != http.StatusTooManyRequests {
		t.Fatalf("%d %v", code, reply)
	}
	if got := len(u.entries(t)); got != maxKeptUploads {
		t.Errorf("%d directories", got)
	}
	for _, abort := range aborts {
		abort()
	}
	if got := len(u.entries(t)); got != 0 || u.up.Count() != 0 {
		t.Errorf("after the aborts: %d directories, Count %d", got, u.up.Count())
	}
	if code, reply := u.putOne(t); code != 200 {
		t.Errorf("after the aborts: %d %v", code, reply)
	}
}

// Uploads, releases, sweeps and evictions at once (go test -race).
func TestUploadConcurrentUseIsRaceFree(t *testing.T) {
	u := newUploadRig(t)
	var wg sync.WaitGroup
	for i := range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 10 {
				code, reply := u.putOne(t)
				if code == 200 {
					if i%2 == 0 {
						u.up.Release([]string{reply["path"]})
					}
				} else if code != http.StatusTooManyRequests {
					t.Errorf("%d %v", code, reply)
				}
				u.advance(time.Minute)
				u.up.Sweep()
				u.up.Count()
			}
		}()
	}
	wg.Wait()
	if got := u.up.Count(); got > maxKeptUploads || len(u.entries(t)) != got {
		t.Errorf("Count %d, directories %d", got, len(u.entries(t)))
	}
}

// WR11: an upload nothing imports goes after an hour, at the next upload or by
// the sweep.
func TestUploadExpires(t *testing.T) {
	u := newUploadRig(t)
	put := func() string {
		code, reply := u.post(t, body{manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{}})})
		if code != 200 {
			t.Fatalf("%d %v", code, reply)
		}
		return reply["path"]
	}
	first := put()
	u.advance(uploadTTL - time.Minute)
	second := put()
	u.up.Sweep()
	if _, err := os.Stat(first); err != nil {
		t.Errorf("removed too early: %v", err)
	}
	u.advance(2 * time.Minute)
	u.up.Sweep()
	if _, err := os.Stat(first); err == nil {
		t.Error("an hour old and still there")
	}
	if _, err := u.grants.Check([]string{first}); err == nil {
		t.Error("an hour old and still granted")
	}
	if _, err := os.Stat(second); err != nil {
		t.Errorf("a young one was removed: %v", err)
	}
	// The next upload sweeps too.
	u.advance(2 * uploadTTL)
	third := put()
	if _, err := os.Stat(second); err == nil {
		t.Error("the next upload did not sweep")
	}
	if got := u.entries(t); len(got) != 1 || !strings.HasPrefix(third, filepath.Join(u.dir, got[0])) {
		t.Errorf("left %v", got)
	}
}

// Release ignores what is not an upload's.
func TestUploadReleaseIgnoresOtherPaths(t *testing.T) {
	u := newUploadRig(t)
	code, reply := u.post(t, body{manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{}})})
	if code != 200 {
		t.Fatal(code)
	}
	outside := t.TempDir()
	u.up.Release([]string{outside, filepath.Dir(reply["path"]), "", "/"})
	if _, err := os.Stat(outside); err != nil {
		t.Error("a path that is not an upload's was removed")
	}
	if _, err := os.Stat(reply["path"]); err != nil {
		t.Errorf("the upload was removed: %v", err)
	}
}

// A choice that is released goes at once (directory and grant), with no wait
// for the grace time, so that replacing a choice again and again never fills
// the four places; releasing it again, or an id that was never one, changes
// nothing.
func TestUploadReleaseFreesThePlaceAtOnce(t *testing.T) {
	u := newUploadRig(t)
	one := func() string {
		code, reply := u.post(t, body{
			manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{fileEntry("a", 1)}}),
			files:    [][]byte{[]byte("x")},
		})
		if code != 200 {
			t.Fatalf("upload: %d %v", code, reply)
		}
		return reply["path"]
	}
	// Ten replacements, no time passing at all: each releases the previous one.
	var held string
	for i := range 10 {
		next := one()
		if held != "" {
			u.up.Release([]string{held})
			if _, err := os.Stat(held); !os.IsNotExist(err) {
				t.Fatalf("replacement %d: the released directory is still there: %v", i, err)
			}
			if _, err := u.grants.Check([]string{held}); err == nil {
				t.Fatalf("replacement %d: the released path is still granted", i)
			}
		}
		held = next
	}
	if got := u.up.Count(); got != 1 {
		t.Errorf("Count = %d, want 1", got)
	}
	// Twice, and what was never an upload: nothing happens, to the one that is kept.
	u.up.Release([]string{held})
	u.up.Release([]string{held})
	u.up.Release([]string{filepath.Join(u.dir, "0123456789abcdef", "r"), "not-a-path"})
	if got := u.up.Count(); got != 0 {
		t.Errorf("Count = %d after the release, want 0", got)
	}
	if got := u.entries(t); len(got) != 0 {
		t.Errorf("left %v", got)
	}
	// Without the release the fifth upload within the grace time is refused.
	for range maxKeptUploads {
		one()
	}
	code, _ := u.putOne(t)
	if code != http.StatusTooManyRequests {
		t.Errorf("fifth held upload: %d, want 429", code)
	}
}

// Release never touches an upload that is still being written, and never
// grants anything: a path that is not granted yet is ignored.
func TestUploadReleaseLeavesARunningUploadAlone(t *testing.T) {
	u := newUploadRig(t)
	finish, _ := u.stalled(t)
	before := u.entries(t)
	if len(before) != 1 {
		t.Fatalf("entries %v", before)
	}
	u.up.Release([]string{filepath.Join(u.dir, before[0]), filepath.Join(u.dir, before[0], "r")})
	if got := u.up.Count(); got != 1 {
		t.Errorf("Count = %d, a running upload was dropped", got)
	}
	finish()
	if got := u.up.Count(); got != 1 {
		t.Errorf("Count = %d after it finished", got)
	}
}

// The upload endpoint obeys WR3 and WR4 before it reads a byte.
func TestUploadGuards(t *testing.T) {
	u := newUploadRig(t)
	ctype, buf := body{manifest: manifestJSON(t, m{"root": "r", "kind": "folder", "files": []m{}})}.encode(t)
	send := func(mod func(*http.Request)) int {
		hr := httptest.NewRequest(http.MethodPost, "/upload", bytes.NewReader(buf.Bytes()))
		hr.Host = appHost
		hr.Header.Set("Origin", "http://"+appHost)
		hr.Header.Set("Content-Type", ctype)
		hr.AddCookie(&http.Cookie{Name: CookieName(port), Value: u.secrets.cookie})
		mod(hr)
		w := httptest.NewRecorder()
		u.s.ServeHTTP(w, hr)
		return w.Code
	}
	if code := send(func(*http.Request) {}); code != 200 {
		t.Fatalf("control: %d", code)
	}
	for name, c := range map[string]struct {
		mod  func(*http.Request)
		want int
	}{
		"no cookie":         {func(r *http.Request) { r.Header.Del("Cookie") }, 401},
		"no Origin":         {func(r *http.Request) { r.Header.Del("Origin") }, 403},
		"artifact Origin":   {func(r *http.Request) { r.Header.Set("Origin", "http://h0123456789abcdef.localhost:8123") }, 403},
		"null Origin":       {func(r *http.Request) { r.Header.Set("Origin", "null") }, 403},
		"cross-site":        {func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, 403},
		"GET":               {func(r *http.Request) { r.Method = http.MethodGet }, 405},
		"foreign host":      {func(r *http.Request) { r.Host = "evil.com:8123" }, 421},
		"service worker":    {func(r *http.Request) { r.Header.Set("Service-Worker", "script") }, 403},
		"x-www-form-urlenc": {func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }, 415},
	} {
		if got := send(c.mod); got != c.want {
			t.Errorf("%s: %d, want %d", name, got, c.want)
		}
	}
	if got := u.entries(t); len(got) != 1 {
		t.Errorf("a refused request wrote: %v", got)
	}
}

// Names are written as sent, byte for byte, composed or not.
func TestUploadKeepsNamesAsSent(t *testing.T) {
	u := newUploadRig(t)
	names := []string{"e\u0301.txt", "日本語.md", "a b.txt", "emoji-😀.txt"}
	var files []m
	var parts [][]byte
	for _, n := range names {
		files = append(files, fileEntry(n, 1))
		parts = append(parts, []byte("x"))
	}
	code, reply := u.post(t, body{manifest: manifestJSON(t, m{"root": "naïve", "kind": "folder", "files": files}), files: parts})
	if code != 200 {
		t.Fatalf("%d %v", code, reply)
	}
	if filepath.Base(reply["path"]) != "naïve" {
		t.Errorf("root %q", filepath.Base(reply["path"]))
	}
	list, _ := os.ReadDir(reply["path"])
	var got []string
	for _, e := range list {
		got = append(got, e.Name())
	}
	slices.Sort(got)
	want := slices.Clone(names)
	slices.Sort(want)
	// APFS keeps the form it was given.
	if !slices.Equal(got, want) {
		t.Errorf("names %q, want %q", got, want)
	}
}
