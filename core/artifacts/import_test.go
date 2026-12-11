package artifacts

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"encoding/json/v2"
	"errors"
	"hash/crc32"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// folder makes a directory called name with the files, whose paths use "/".
func (f *fixture) folder(name string, files map[string]string) string {
	f.t.Helper()
	dir := filepath.Join(f.t.TempDir(), name)
	if err := os.Mkdir(dir, 0o700); err != nil {
		f.t.Fatal(err)
	}
	for p, content := range files {
		f.write(filepath.Join(dir, filepath.FromSlash(p)), content)
	}
	return dir
}

// file makes one file called name.
func (f *fixture) file(name, content string) string {
	f.t.Helper()
	p := filepath.Join(f.t.TempDir(), name)
	f.write(p, content)
	return p
}

// member is one entry of a zip made by a test. change alters the header after
// it is filled in, to make it lie.
type member struct {
	name    string
	content string
	mode    fs.FileMode
	change  func(*zip.FileHeader)
}

func plain(name, content string) member { return member{name: name, content: content} }

// zipFile writes a zip whose headers are exactly those of the members.
func (f *fixture) zipFile(name string, members ...member) string {
	f.t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, m := range members {
		var packed bytes.Buffer
		z, err := flate.NewWriter(&packed, flate.BestSpeed)
		if err != nil {
			f.t.Fatal(err)
		}
		io.WriteString(z, m.content)
		z.Close()
		method := zip.Deflate
		if strings.HasSuffix(m.name, "/") {
			// A directory has no data.
			method, packed = zip.Store, bytes.Buffer{}
		}
		h := &zip.FileHeader{Name: m.name, Method: method, CRC32: crc32.ChecksumIEEE([]byte(m.content)),
			CompressedSize64: uint64(packed.Len()), UncompressedSize64: uint64(len(m.content))}
		if m.mode != 0 {
			h.SetMode(m.mode)
		}
		if m.change != nil {
			m.change(h)
		}
		out, err := w.CreateRaw(h)
		if err != nil {
			f.t.Fatal(err)
		}
		if _, err := out.Write(packed.Bytes()); packed.Len() > 0 && err != nil {
			f.t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		f.t.Fatal(err)
	}
	return f.file(name, b.String())
}

// stored returns the files of an artifact with their content, and checks that
// each is 0600 and each directory 0700.
func (f *fixture) stored(id string) map[string]string {
	f.t.Helper()
	root := filepath.Join(f.items, id)
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		want := fs.FileMode(0o600)
		if d.IsDir() {
			want = fs.ModeDir | 0o700
		}
		if info.Mode() != want {
			f.t.Errorf("%s has mode %v, want %v", p, info.Mode(), want)
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out
}

// names returns what a directory holds.
func (f *fixture) names(dir string) []string {
	f.t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// nothingKept fails when an import left a file or a record.
func (f *fixture) nothingKept() {
	f.t.Helper()
	if got := f.names(f.items); len(got) != 0 {
		f.t.Errorf("items holds %q", got)
	}
	if got := f.names(f.staging); len(got) != 0 {
		f.t.Errorf("staging holds %q", got)
	}
	if n := f.count("SELECT COUNT(*) FROM artifacts"); n != 0 {
		f.t.Errorf("%d records", n)
	}
}

func (f *fixture) create(path string) ArtifactCreated {
	f.t.Helper()
	got, err := f.Create(ctx, ArtifactCreate{Paths: []string{path}})
	if err != nil {
		f.t.Fatal(err)
	}
	return got
}

// refused checks that both Inspect and Create refuse the path with the message,
// and that nothing stays.
func (f *fixture) refused(path, message string) {
	f.t.Helper()
	if _, err := f.Inspect(ctx, []string{path}); err == nil || err.Error() != message {
		f.t.Errorf("Inspect: %v, want %q", err, message)
	}
	f.refusedByCreate(path, message)
}

func (f *fixture) refusedByCreate(path, message string) {
	f.t.Helper()
	if _, err := f.Create(ctx, ArtifactCreate{Paths: []string{path}}); err == nil || err.Error() != message {
		f.t.Errorf("Create: %v, want %q", err, message)
	}
	f.nothingKept()
}

func TestImportFile(t *testing.T) {
	f := newFixture(t)
	for _, tc := range []struct{ name, content, kind, entry, title, id string }{
		{"Report.HTML", "<title>Q3 &amp; Q4</title>", KindHTML, "index.html", "Q3 & Q4", "q3-q4"},
		{"page.htm", "<p>x</p>", KindHTML, "index.html", "page", "page"},
		{"notes.md", "# Release  notes\n\n## One\n\nText.", KindMarkdown, "index.md", "Release notes", "release-notes"},
		{"chart.tsx", "export default function RampUp() {}", KindTSX, "index.tsx", "Ramp Up", "ramp-up"},
		{"index.jsx", "const x = 1", KindTSX, "index.jsx", "Untitled", "untitled"},
	} {
		got := f.create(f.file(tc.name, tc.content))
		a := got.Artifact
		if a.Kind != tc.kind || a.Entry != tc.entry || a.Title != tc.title || a.ID != tc.id ||
			a.Source != SourceFile || a.OriginName != tc.name || a.Files != 1 || a.Size != int64(len(tc.content)) {
			t.Errorf("%s: %+v", tc.name, a)
		}
		if got.Notes == nil || len(got.Notes) != 0 || a.Tags == nil || a.CreatedAt != f.clock {
			t.Errorf("%s: %+v", tc.name, got)
		}
		if files := f.stored(a.ID); len(files) != 1 || files[tc.entry] != tc.content {
			t.Errorf("%s: stored %q", tc.name, files)
		}
		view, err := f.Get(ctx, a.ID)
		if err != nil || view.State != StateOK || asJSON(t, view.Artifact) != asJSON(t, a) {
			t.Errorf("%s: Get %s, %v", tc.name, asJSON(t, view), err)
		}
		if (a.MDPreview != nil) != (tc.kind == KindMarkdown) {
			t.Errorf("%s: preview %+v", tc.name, a.MDPreview)
		}
	}
	if got := f.names(f.staging); len(got) != 0 {
		t.Errorf("staging holds %q", got)
	}
	info, err := os.Stat(filepath.Join(f.items, "page"))
	if err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("folder of an artifact: %v, %v", info.Mode(), err)
	}
}

func TestImportMetadata(t *testing.T) {
	f := newFixture(t)
	page := f.file("page.html", "<title>From the page</title>")
	req := ArtifactCreate{Paths: []string{page}, Slug: "my-slug", Title: "  Given  ", Description: " a\r\nb ", Tags: []string{"B b", "a"}}
	got, err := f.Create(ctx, req)
	if err != nil {
		t.Fatal(err)
	}
	a := got.Artifact
	if a.ID != "my-slug" || a.Title != "Given" || a.Description != "a\nb" || !slices.Equal(a.Tags, []string{"a", "b-b"}) {
		t.Errorf("%+v", a)
	}
	again, err := f.Create(ctx, req)
	if err != nil || again.Artifact.ID != "my-slug-2" {
		t.Errorf("second: %q, %v", again.Artifact.ID, err)
	}
	// A slug that is not an id is ignored, and a long origin name is cut.
	long, err := f.Create(ctx, ArtifactCreate{Paths: []string{f.file(strings.Repeat("n", 230)+".html", "x")}, Slug: "Not A Slug"})
	if err != nil || len(long.Artifact.OriginName) != maxOriginNameRunes || long.Artifact.ID != strings.Repeat("n", 60) {
		t.Errorf("long: %+v, %v", long.Artifact, err)
	}
	before := len(f.names(f.items))
	for _, bad := range []ArtifactCreate{
		{Title: "a\nb"},
		{Title: strings.Repeat("t", 201)},
		{Description: strings.Repeat("d", 2001)},
		{Tags: []string{strings.Repeat("g", 41)}},
	} {
		bad.Paths = []string{page}
		if _, err := f.Create(ctx, bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if len(f.names(f.items)) != before {
		t.Error("a refused artifact left files")
	}
}

func TestImportRefusesFile(t *testing.T) {
	f := newFixture(t)
	f.refused(f.file("data.json", "{}"), "data.json is not supported")
	f.refused(f.file("script.ts", "x"), "script.ts is not supported")
	f.refused(f.file("blank.md", " \r\n\t\v\f "), "blank.md is empty")
	f.refused(f.file("zero.html", ""), "zero.html is empty")
	f.refused(filepath.Join(t.TempDir(), "gone.html"), "gone.html could not be read")
	f.refused("relative.html", "bad path")
	if os.Geteuid() != 0 {
		locked := f.file("locked.html", "x")
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		f.refused(locked, "locked.html could not be read")
	}
	// A name long and random enough to look like a token is shown as it is.
	token := "Zm9vYmFyQmF6MTIzNDU2Nzg5MFF3ZXJ0eVVpb3A.exe"
	f.refused(f.file(token, "x"), token+" is not supported")

	for _, tc := range []struct {
		paths   []string
		message string
	}{
		{nil, "Choose a file, folder or zip to continue"},
		{[]string{"/a", "/b"}, "Drop one file, one folder or one .zip at a time"},
	} {
		if _, err := f.Inspect(ctx, tc.paths); err == nil || err.Error() != tc.message {
			t.Errorf("%q: %v", tc.paths, err)
		}
		if _, err := f.Create(ctx, ArtifactCreate{Paths: tc.paths}); err == nil || err.Error() != tc.message {
			t.Errorf("%q: %v", tc.paths, err)
		}
	}
	f.limit.bytes = 4
	f.refused(f.file("big.html", "12345"), "upload too large (limit 200 MB)")
	if defaultLimits.bytes != 200*1024*1024 || defaultLimits.files != 2000 {
		t.Errorf("limits %+v", defaultLimits)
	}
}

func TestImportFollowsOnlyTheChosenLink(t *testing.T) {
	f := newFixture(t)
	target := f.folder("site", map[string]string{"index.html": "x"})
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	if got := f.create(link); got.Artifact.Source != SourceFolder || got.Artifact.OriginName != "link" {
		t.Errorf("%+v", got.Artifact)
	}
}

func TestImportFolder(t *testing.T) {
	f := newFixture(t)
	dir := f.folder("My Site v1.2", map[string]string{
		"Index.HTML":        "<p>home</p>",
		"index.md":          "# md",
		"assets/app.js":     "1",
		".DS_Store":         "junk",
		"assets/.DS_Store":  "junk",
		"__MACOSX/._x":      "junk",
		"sub/__MACOSX/deep": "junk",
	})
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	got := f.create(dir)
	a := got.Artifact
	if a.Source != SourceFolder || a.Kind != KindHTML || a.Entry != "index.html" || a.OriginName != "My Site v1.2" ||
		a.Title != "My Site v1.2" || a.ID != "my-site-v1-2" || a.Files != 3 || a.Size != 11+4+1 {
		t.Errorf("%+v", a)
	}
	if !slices.Equal(got.Notes, []string{"Both index.html and index.md found, using index.html."}) {
		t.Errorf("notes %q", got.Notes)
	}
	files := f.stored(a.ID)
	if len(files) != 3 || files["index.html"] != "<p>home</p>" || files["assets/app.js"] != "1" {
		t.Errorf("stored %q", files)
	}
	if top := f.names(filepath.Join(f.items, a.ID)); !slices.Equal(top, []string{"assets", "index.html", "index.md"}) {
		t.Errorf("top %q", top)
	}
}

// A chosen folder keeps its directories, also one around everything; the error
// names the one to choose instead.
func TestImportFolderKeepsItsDirectories(t *testing.T) {
	f := newFixture(t)
	kept := f.create(f.folder("keep", map[string]string{"index.html": "x", "dist/index.html": "y"}))
	if files := f.stored(kept.Artifact.ID); len(files) != 2 || files["dist/index.html"] != "y" {
		t.Errorf("stored %q", files)
	}
	clearItems(f)

	missing := "No index.html, index.md, index.tsx or index.jsx found in this folder"
	f.refused(f.folder("wrap", map[string]string{"dist/index.html": "x", "dist/img/a.png": "p", ".env": "X=invented"}),
		missing+"\nFound dist/index.html. Choose the dist folder instead.")
	// The name as it is, the entry that wins, at any depth.
	f.refused(f.folder("deeper", map[string]string{"readme.txt": "x", "a/b/index.jsx": "1", "a/b/Index.MD": "2"}),
		missing+"\nFound a/b/Index.MD. Choose the a/b folder instead.")
	// Two places: none is the one.
	f.refused(f.folder("two", map[string]string{"a/index.html": "x", "b/index.html": "x"}), missing)
	// A zip has no such directory to choose.
	f.refused(f.zipFile("z.zip", plain("a/index.html", "x"), plain("b.txt", "x")),
		"No index.html, index.md, index.tsx or index.jsx found in this zip")
}

// Both Inspect and Create report the notes.
func (f *fixture) bothNotes(path string, want ...string) ArtifactCreated {
	f.t.Helper()
	inspected, err := f.Inspect(ctx, []string{path})
	if err != nil {
		f.t.Fatal(err)
	}
	created := f.create(path)
	if !slices.Equal(inspected.Notes, want) || !slices.Equal(created.Notes, want) {
		f.t.Errorf("notes of Inspect %q, of Create %q, want %q", inspected.Notes, created.Notes, want)
	}
	if inspected.FileCount != created.Artifact.Files || inspected.Size != created.Artifact.Size {
		f.t.Errorf("inspected %d files of %d bytes, made %d of %d", inspected.FileCount, inspected.Size,
			created.Artifact.Files, created.Artifact.Size)
	}
	return created
}

// Hidden and sensitive files, with invented content.
var private = map[string]string{
	".env":                      "SECRET=invented",
	".git/config":               "invented",
	".git/objects/aa":           "invented",
	"assets/.cache":             "invented",
	"node_modules/pkg/index.js": "invented",
	"sub/Node_Modules/x.js":     "invented",
	"cert.PEM":                  "invented",
	"keys/server.key":           "invented",
	"keys/a.p12":                "invented",
	"keys/b.pfx":                "invented",
	"id_rsa":                    "invented",
	"id_dsa.pub":                "invented",
	"ID_ECDSA":                  "invented",
	"deep/id_ed25519_work":      "invented",
	".well-known/.hidden":       "invented",
}

// What is not private, though it comes close.
var public = map[string]string{
	"index.html":               "x",
	".well-known/security.txt": "x",
	"monkey.txt":               "x",
	"keys.txt":                 "x",
	"my_id_rsa":                "x",
	"node_modules.md":          "x",
	"docs/node_modules":        "x",
	"backup.key/readme.txt":    "x",
}

// The private files above: each directory left out is one.
const privateNote = "Skipped 14 hidden or sensitive files: .env, .git/, .well-known/.hidden, ID_ECDSA, assets/.cache, …"

func TestImportSkipsHiddenAndSensitive(t *testing.T) {
	all := maps.Clone(public)
	maps.Copy(all, private)
	var members []member
	for _, p := range slices.Sorted(maps.Keys(all)) {
		members = append(members, plain(p, all[p]))
	}
	for source, make := range map[string]func(*fixture) string{
		"folder": func(f *fixture) string { return f.folder("site", all) },
		"zip":    func(f *fixture) string { return f.zipFile("site.zip", members...) },
	} {
		t.Run(source, func(t *testing.T) {
			f := newFixture(t)
			p := make(f)
			got := f.bothNotes(p, privateNote)
			if files := f.stored(got.Artifact.ID); !maps.Equal(files, public) {
				t.Errorf("stored %q", slices.Sorted(maps.Keys(files)))
			}
		})
	}
}

// Each pattern of a sensitive name, in either case and below a directory, and
// names that come close and are imported (G11 item 1).
func TestSensitiveNames(t *testing.T) {
	for _, c := range []struct {
		pattern     string
		left, taken []string
	}{
		{"*.p8", []string{"AuthKey_X.p8", "a.P8"}, []string{"p8.js", "a.p8.md", "a.mp8"}},
		{"*.jks", []string{"release.jks", "A.JKS"}, []string{"jks.ts", "a.jks.md"}},
		{"*.keystore", []string{"debug.keystore", "A.KeyStore"}, []string{"keystore.ts", "keystore"}},
		{"*.ppk", []string{"putty.ppk", "A.PPK"}, []string{"ppk.txt", "a.ppk.md"}},
		{"*.kdbx", []string{"vault.kdbx", "A.Kdbx"}, []string{"kdbx.md", "a.kdbx.txt"}},
		{"*.env", []string{"prod.env", "PROD.ENV", ".env"}, []string{"env.ts", "env", "environment.js", "a.env.md"}},
		{"credentials*.json", []string{"credentials.json", "credentials-prod.json", "Credentials.JSON"},
			[]string{"credentials.md", "credentials.json.md", "my-credentials.json", "credentials.ts"}},
		{"client_secret*.json", []string{"client_secret.json", "client_secret_123.apps.json", "CLIENT_SECRET.json"},
			[]string{"client_secret.md", "client.json", "client_secret.json.md"}},
		{"service-account*.json", []string{"service-account.json", "service-account-ci.json", "Service-Account.Json"},
			[]string{"service-account.md", "service.json", "account.json"}},
		{"secrets.yaml", []string{"secrets.yaml", "Secrets.YAML"},
			[]string{"secrets.yaml.md", "my-secrets.yaml", "secrets.md", "config.yaml"}},
		{"*.tfstate", []string{"terraform.tfstate", "A.TFState"}, []string{"tfstate.ts", "a.tfstate.md"}},
		{"*.tfvars", []string{"prod.tfvars", "A.TFVARS"}, []string{"tfvars.md", "main.tf"}},
		{"*.sqlite", []string{"data.sqlite", "A.SQLite"}, []string{"sqlite.js", "a.sqlite.md"}},
		{"*.tfstate.backup", []string{"terraform.tfstate.backup", "A.TFState.BACKUP"},
			[]string{"tfstate.backup", "a.tfstate.backup.md", "a.tfstate-backup", "notes.backup", "a.tfstatebackup"}},
		{"*.sqlite3", []string{"db.sqlite3", "A.SQLite3"}, []string{"sqlite3", "sqlite3.js", "a.sqlite3.md", "a.sqlite4"}},
		{"*.sqlite-wal", []string{"db.sqlite-wal", "A.SQLITE-WAL"},
			[]string{"sqlite-wal", "a.sqlite_wal", "a.sqlite-wal.md", "a.db-wal"}},
		{"*.sqlite-journal", []string{"db.sqlite-journal", "A.Sqlite-Journal"},
			[]string{"sqlite-journal", "a.sqlite.journal", "a.sqlite-journal.md", "my-journal"}},
		{"secrets.yml", []string{"secrets.yml", "Secrets.YML"},
			[]string{"secrets.yml.md", "my-secrets.yml", "secret.yml", "secrets.ym", "config.yml"}},
		{"serviceAccountKey.json", []string{"serviceAccountKey.json", "serviceaccountkey.json", "SERVICEACCOUNTKEY.JSON"},
			[]string{"serviceAccountKey.json.md", "serviceAccountKey.ts", "myServiceAccountKey.json",
				"serviceAccountKey-2.json", "serviceAccount.json"}},
		{"no pattern", nil, []string{"data.json", "package.json", "index.html", "app.ts"}},
	} {
		t.Run(c.pattern, func(t *testing.T) {
			for _, name := range c.left {
				for _, p := range []string{name, "a/b/" + name} {
					if got := skippedPart(p, false); got != p {
						t.Errorf("skippedPart(%q) = %q, want it left out", p, got)
					}
				}
			}
			for _, name := range c.taken {
				for _, p := range []string{name, "a/b/" + name} {
					if got := skippedPart(p, false); got != "" {
						t.Errorf("skippedPart(%q) = %q, want it imported", p, got)
					}
				}
			}
		})
	}
}

// The data file is read by Go and by the TSX tool (tools/tsx-artifact/paths.ts):
// only what both match alike may be in it, and an empty list would pass all.
func TestSensitiveList(t *testing.T) {
	names := sensitiveNames()
	if len(names) < 27 {
		t.Fatalf("%d patterns", len(names))
	}
	for _, pattern := range names {
		if pattern == "" || pattern != strings.ToLower(pattern) || strings.ContainsAny(pattern, "?[]\\/") {
			t.Errorf("pattern %q: want lowercase with no special character but *", pattern)
		}
	}
}

// The added names are left out of a folder and a zip alike, and reported.
func TestImportSkipsSecretFiles(t *testing.T) {
	left := []string{"AuthKey.p8", "app.jks", "app.keystore", "client_secret_1.json", "credentials.json",
		"deploy/PROD.ENV", "deploy/secrets.yaml", "host.ppk", "infra/prod.tfvars", "infra/terraform.tfstate",
		"service-account-ci.json", "store.sqlite", "vault.kdbx",
		"deploy/secrets.yml", "infra/terraform.tfstate.backup", "keys/serviceAccountKey.json", "store.sqlite-journal",
		"store.sqlite-wal", "store.sqlite3"}
	taken := map[string]string{"index.html": "x", "env.ts": "x", "credentials.md": "x", "secrets.yaml.md": "x",
		"data.json": "x", "old.env/readme.txt": "x"}
	all := maps.Clone(taken)
	for _, p := range left {
		all[p] = "invented"
	}
	var members []member
	for _, p := range slices.Sorted(maps.Keys(all)) {
		members = append(members, plain(p, all[p]))
	}
	for source, make := range map[string]func(*fixture) string{
		"folder": func(f *fixture) string { return f.folder("site", all) },
		"zip":    func(f *fixture) string { return f.zipFile("site.zip", members...) },
	} {
		t.Run(source, func(t *testing.T) {
			f := newFixture(t)
			got := f.bothNotes(make(f), "Skipped 19 hidden or sensitive files: "+
				"AuthKey.p8, app.jks, app.keystore, client_secret_1.json, credentials.json, …")
			if files := f.stored(got.Artifact.ID); !maps.Equal(files, taken) {
				t.Errorf("stored %q", slices.Sorted(maps.Keys(files)))
			}
		})
	}
}

func TestImportSkipNotes(t *testing.T) {
	f := newFixture(t)
	// Five paths are named whole; junk is dropped without a word.
	f.bothNotes(f.folder("five", map[string]string{"index.html": "x", "index.md": "x", ".e": "", ".d": "", ".c": "",
		".b": "", ".a\nb": "", ".DS_Store": "", "__MACOSX/.env": ""}),
		"Both index.html and index.md found, using index.html.",
		"Skipped 5 hidden or sensitive files: .ab, .b, .c, .d, .e")
	// A zip loses the directory around what is left.
	got := f.bothNotes(f.zipFile("w.zip", plain("proj/index.html", "x"), plain(".gitignore", "x")),
		"Skipped 1 hidden or sensitive files: .gitignore")
	if files := f.stored(got.Artifact.ID); len(files) != 1 || files["index.html"] != "x" {
		t.Errorf("stored %q", files)
	}
}

// What is left out counts towards no limit and is not read.
func TestImportSkippedCountTowardsNothing(t *testing.T) {
	f := newFixture(t)
	f.limit = limits{bytes: 10, files: 3}
	big := strings.Repeat("s", 100)
	files := map[string]string{"index.html": "x", "a": "", "b": "", ".env": big, "x.pem": big}
	for i := range 20 {
		files["node_modules/"+strconv.Itoa(i)+"/index.js"] = big
	}
	dir := f.folder("site", files)
	if os.Geteuid() != 0 {
		// Opening either would fail.
		for _, p := range []string{".env", "node_modules"} {
			p = filepath.Join(dir, p)
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { os.Chmod(p, 0o700) })
		}
	}
	if got := f.bothNotes(dir, "Skipped 3 hidden or sensitive files: .env, node_modules/, x.pem"); got.Artifact.Files != 3 {
		t.Errorf("%+v", got.Artifact)
	}
	// A zip keeps its bound on how many entries it lists, and on its own size.
	f.limit.bytes = 1000
	got := f.bothNotes(f.zipFile("t.zip", plain("index.html", "x"), plain("a", ""), plain("b", ""),
		plain(".env", strings.Repeat("s", 5000)), member{name: "node_modules/x", content: "x",
			change: func(h *zip.FileHeader) { h.CRC32++ }}),
		"Skipped 2 hidden or sensitive files: .env, node_modules/")
	if got.Artifact.Files != 3 || got.Artifact.Size != 1 {
		t.Errorf("%+v", got.Artifact)
	}
}

// A bad path or a link refuses a zip, also where nothing would be imported.
func TestZipChecksWhatItSkips(t *testing.T) {
	f := newFixture(t)
	index := plain("index.html", "x")
	f.refused(f.zipFile("t.zip", index, plain(".git/../../evil", "x")), "unsafe path in upload: .git/../../evil")
	f.refused(f.zipFile("t.zip", index, member{name: "node_modules/.bin/x", content: "y", mode: fs.ModeSymlink | 0o777}),
		"symlinks are not allowed: node_modules/.bin/x")
	f.refused(f.zipFile("t.zip", plain(".env", "x")), "This zip is empty")
	f.refused(f.folder("only", map[string]string{".env": "x"}), "This folder is empty")
}

func TestImportRefusesPrivateFile(t *testing.T) {
	f := newFixture(t)
	for _, name := range []string{".notes.md", ".env", "id_rsa.md", "ID_ED25519.html", "server.key", "cert.pem",
		"Prod.env", "credentials.json", "secrets.yaml", "secrets.yml", "serviceAccountKey.json", "store.sqlite",
		"store.sqlite3"} {
		f.refused(f.file(name, "invented"), name+" looks like a hidden or sensitive file and was not imported")
	}
	// A zip is judged by what it holds.
	f.create(f.zipFile(".site.zip", plain("index.html", "x")))
}

func TestImportRefusesFolder(t *testing.T) {
	f := newFixture(t)
	f.refused(f.folder("empty", nil), "This folder is empty")
	f.refused(f.folder("junk", map[string]string{".DS_Store": "x"}), "This folder is empty")
	f.refused(f.folder("none", map[string]string{"a.txt": "x"}),
		"No index.html, index.md, index.tsx or index.jsx found in this folder")
	f.refused(f.folder("back", map[string]string{"index.html": "x", `a\b`: "x"}), `unsafe path in upload: a\b`)
	f.refused(f.folder("ctrl", map[string]string{"index.html": "x", "a\\\nb": "x"}), `unsafe path in upload: a\b`)
	// Junk is checked like any file.
	f.refused(f.folder("badjunk", map[string]string{"index.html": "x", `__MACOSX/a\b`: "x"}), `unsafe path in upload: __MACOSX/a\b`)
	deep := strings.Repeat("d/", maxPathSegments) + "f"
	f.refused(f.folder("deep", map[string]string{"index.html": "x", deep: "x"}), "unsafe path in upload: "+deep)
	endless := strings.Repeat("e/", maxWalkDepth+1) + "f"
	f.refused(f.folder("endless", map[string]string{"index.html": "x", endless: "x"}),
		"unsafe path in upload: "+shownPath(endless))

	if os.Geteuid() != 0 {
		locked := f.folder("locked", map[string]string{"index.html": "x", "sub/a": "x"})
		sub := filepath.Join(locked, "sub")
		if err := os.Chmod(sub, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(sub, 0o700) })
		f.refused(locked, "The folder could not be read")

		unread := f.folder("unread", map[string]string{"index.html": "x", "a": "x"})
		if err := os.Chmod(filepath.Join(unread, "a"), 0); err != nil {
			t.Fatal(err)
		}
		f.refusedByCreate(unread, "The folder could not be read")
	}
}

// A link inside a folder is left out, never followed.
func TestImportSkipsLinks(t *testing.T) {
	f := newFixture(t)
	secret := f.file("secret", "SECRET")
	dir := f.folder("links", map[string]string{"index.html": "x", ".env": "X=invented"})
	for name, target := range map[string]string{"file": secret, "dir": filepath.Dir(secret), "dangling": "/nowhere",
		"inside": ".env", "index.md": "index.html"} {
		if err := os.Symlink(target, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	// A hidden link is one of the hidden; junk says nothing.
	for _, name := range []string{".link", ".DS_Store"} {
		if err := os.Symlink(secret, filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	got := f.bothNotes(dir, "Skipped 2 hidden or sensitive files: .env, .link", "Skipped 5 links or special files")
	if files := f.stored(got.Artifact.ID); len(files) != 1 || files["index.html"] != "x" {
		t.Errorf("stored %q", files)
	}
	clearItems(f)

	// A link is no entry.
	only := f.folder("only", map[string]string{"a.txt": "x"})
	if err := os.Symlink(secret, filepath.Join(only, "index.html")); err != nil {
		t.Fatal(err)
	}
	f.refused(only, "No index.html, index.md, index.tsx or index.jsx found in this folder")
}

func TestImportFolderLimits(t *testing.T) {
	f := newFixture(t)
	f.limit = limits{bytes: 10, files: 3}
	// Junk counts towards both limits of a folder.
	f.refused(f.folder("many", map[string]string{"index.html": "x", "a": "", "b": "", ".DS_Store": ""}), "too many files (limit 2000)")
	f.refused(f.folder("big", map[string]string{"index.html": "x", ".DS_Store": strings.Repeat("j", 10)}), "upload too large (limit 200 MB)")
	f.create(f.folder("fits", map[string]string{"index.html": "12345678", "a": "9", "b": "0"}))

	dirs := f.folder("dirs", map[string]string{"index.html": "x"})
	for i := range 5*f.limit.files + 1 {
		if err := os.Mkdir(filepath.Join(dirs, strconv.Itoa(i)), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.Inspect(ctx, []string{dirs}); !errors.Is(err, ErrTooManyFiles) {
		t.Errorf("directories: %v", err)
	}
}

// What was counted decides, not what was declared when the upload was opened.
func TestImportCountsBytes(t *testing.T) {
	f := newFixture(t)
	f.limit.bytes = 10
	lying := func(content string) uploadFile {
		return uploadFile{path: "index.html", size: 1, open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(content)), nil
		}}
	}
	u := &upload{source: SourceFolder, files: []uploadFile{lying("123456"), lying("78901")}}
	u.files[1].path = "b"
	dir := t.TempDir()
	if _, _, err := f.stage(ctx, dir, u, "index.html"); !errors.Is(err, ErrTooLarge) {
		t.Errorf("got %v", err)
	}
	info, err := os.Stat(filepath.Join(dir, "b"))
	if err != nil || info.Size() > 5 {
		t.Errorf("wrote %v bytes, %v", info.Size(), err)
	}
}

// A staged file is never overwritten.
func TestImportNeverOverwrites(t *testing.T) {
	f := newFixture(t)
	dir := t.TempDir()
	f.write(filepath.Join(dir, "a"), "old")
	for _, p := range []string{"a", "a/b"} {
		u := &upload{source: SourceFolder, files: []uploadFile{{path: p, open: func() (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("new")), nil
		}}}}
		if _, _, err := f.stage(ctx, dir, u, ""); err == nil || err.Error() != "duplicate path in upload: "+p {
			t.Errorf("%s: %v", p, err)
		}
	}
	if data, _ := os.ReadFile(filepath.Join(dir, "a")); string(data) != "old" {
		t.Errorf("overwritten: %q", data)
	}
}

func TestImportIsAtomic(t *testing.T) {
	f := newFixture(t)
	page := f.file("page.html", "x")

	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	for _, p := range []string{page, f.folder("site", map[string]string{"index.html": "x"})} {
		if _, err := f.Create(cancelled, ArtifactCreate{Paths: []string{p}}); !errors.Is(err, context.Canceled) {
			t.Errorf("cancelled: %v", err)
		}
	}
	f.nothingKept()

	// The record fails after the files are in place.
	if _, err := f.db.Exec("CREATE TRIGGER refuse BEFORE INSERT ON artifact_tags BEGIN SELECT RAISE(ABORT, 'refused'); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Create(ctx, ArtifactCreate{Paths: []string{page}, Tags: []string{"a"}}); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Errorf("got %v", err)
	}
	f.nothingKept()
}

func TestImportAtTheSameTime(t *testing.T) {
	f := newFixture(t)
	page := f.file("page.html", "x")
	var wg sync.WaitGroup
	ids := make([]string, 8)
	for i := range ids {
		wg.Go(func() {
			got, err := f.Create(ctx, ArtifactCreate{Paths: []string{page}})
			if err != nil {
				t.Error(err)
			}
			ids[i] = got.Artifact.ID
		})
	}
	wg.Wait()
	slices.Sort(ids)
	if len(slices.Compact(ids)) != 8 || len(f.names(f.items)) != 8 {
		t.Errorf("ids %q", ids)
	}
}

// Vietnamese names, composed (NFC) and decomposed (NFD), are stored byte for
// byte. Spelled with escapes so that no editor can change the form.
const (
	nfcName = "B\u00e1o c\u00e1o \u0111\u1ec1 t\u00e0i"           // Báo cáo đề tài
	nfdName = "Ba\u0301o ca\u0301o \u0111e\u0302\u0300 ta\u0300i" // the same, decomposed
)

func TestImportVietnameseNames(t *testing.T) {
	for form, name := range map[string]string{"nfc": nfcName, "nfd": nfdName} {
		t.Run(form, func(t *testing.T) {
			f := newFixture(t)
			inner := name + "/" + name + ".txt"
			sources := map[string]string{
				"file":   f.file(name+".md", "text"),
				"folder": f.folder(name, map[string]string{"index.md": "# " + name, inner: "x"}),
				"zip":    f.zipFile(name+".zip", plain("index.md", "# "+name), plain(inner, "x")),
			}
			for source, p := range sources {
				a := f.create(p).Artifact
				if a.Title != name {
					t.Errorf("%s: title %+q", source, a.Title)
				}
				origin := map[string]string{"file": name + ".md", "folder": name, "zip": name + ".zip"}[source]
				if a.OriginName != origin {
					t.Errorf("%s: origin name %+q", source, a.OriginName)
				}
				if source == "file" {
					continue
				}
				if files := f.stored(a.ID); files[inner] != "x" {
					t.Errorf("%s: stored %+q", source, files)
				}
				got, err := f.Inspect(ctx, []string{p})
				if err != nil || !slices.Contains(got.Files, inner) {
					t.Errorf("%s: inspected %+q, %v", source, got.Files, err)
				}
			}
			// The server's slug is ASCII: both forms lose their accents alike.
			if ids := f.names(f.items); !slices.Contains(ids, "bao-cao-de-tai") {
				t.Errorf("ids %q", ids)
			}
		})
	}
}

// Both forms of one name are two paths, but one file to macOS: Inspect says so
// as Create does, whatever the file system.
func TestImportBothFormsOfOneName(t *testing.T) {
	f := newFixture(t)
	p := f.zipFile("both.zip", plain("index.md", "x"), plain(nfdName, "1"), plain(nfcName, "2"))
	f.refused(p, "duplicate path in upload: "+nfcName)
	// Case and form together, and a file against a directory.
	upper := "B\u00c1O"
	f.refused(f.zipFile("case.zip", plain("index.md", "x"), plain("Ba\u0301o", "1"), plain(upper, "2")),
		"duplicate path in upload: "+upper)
	f.refused(f.zipFile("dir.zip", plain("index.md", "x"), plain("Ba\u0301o", "1"), plain("b\u00e1o/c", "2")),
		"duplicate path in upload: b\u00e1o/c")
}

func TestImportNotUTF8Content(t *testing.T) {
	f := newFixture(t)
	a := f.create(f.file("latin1.md", "# Caf\xe9\n\nna\xefve")).Artifact
	if files := f.stored(a.ID); files["index.md"] != "# Caf\xe9\n\nna\xefve" {
		t.Errorf("stored %q", files)
	}
	source, err := f.Source(ctx, a.ID)
	if err != nil || source.Text != "# Caf\uFFFD\n\nna\uFFFDve" {
		t.Errorf("source %q, %v", source.Text, err)
	}
	// The encoder of the bindings refuses text that is not UTF-8.
	inspected, err := f.Inspect(ctx, []string{f.file("latin1.tsx", "// Caf\xe9")})
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []any{a, source, inspected} {
		if _, err := json.Marshal(v); err != nil {
			t.Error(err)
		}
	}
}

func TestPathRules(t *testing.T) {
	segment := strings.Repeat("s", 120)
	for _, ok := range []string{
		"a", "a/b.txt", ".hidden", "..a", "a..", "a b/c d", "ab:c/d", "1:x", nfcName, nfdName,
		strings.Repeat("a/", maxPathSegments-1) + "b", segment + "/" + segment[:119],
	} {
		if err := checkPath(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{
		"", ".", "..", "/a", "//a", "a/", "a//b", "./a", "a/./b", "../a", "a/..", "a/../b",
		`a\b`, `..\a`, `\\host\share`, "a\x00b", "c:", "C:/x", "z:x", "a:b/c", "a\xffb",
		strings.Repeat("a/", maxPathSegments) + "b", segment + "/" + segment,
	} {
		if err := checkPath(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	shown := checkPath("/a\n\x1b[31m" + strings.Repeat("é", 300)).Error()
	if want := "unsafe path in upload: /a[31m" + strings.Repeat("é", 114); shown != want {
		t.Errorf("shown %q", shown)
	}
}

func TestPathSettle(t *testing.T) {
	run := func(paths ...string) ([]string, error) {
		var files []uploadFile
		for _, p := range paths {
			files = append(files, uploadFile{path: p})
		}
		files, err := settle(files)
		unwrap(files)
		out := []string{}
		for _, f := range files {
			out = append(out, f.path)
		}
		return out, err
	}
	for _, tc := range []struct{ in, want []string }{
		{[]string{"x/b", "x/a/c", "__MACOSX/x/b", "x/.DS_Store"}, []string{"a/c", "b"}},
		{[]string{"x/x/a"}, []string{"x/a"}},
		{[]string{"x/a", "y/b"}, []string{"x/a", "y/b"}},
		{[]string{"x/a", "root"}, []string{"root", "x/a"}},
		{[]string{"X/a", "x/b"}, []string{"X/a", "x/b"}},
		{[]string{"__macosx/a", ".ds_store"}, []string{".ds_store", "__macosx/a"}},
		{[]string{".DS_Store"}, []string{}},
	} {
		if got, err := run(tc.in...); err != nil || !slices.Equal(got, tc.want) {
			t.Errorf("%q: %q, %v", tc.in, got, err)
		}
	}
	for _, paths := range [][]string{
		{"a", "a"}, {"a", "A"}, {"d/\u0110", "d/\u0111"}, {"\u00e9", "E\u0301"},
		{"a", "a/b"}, {"A", "a/b"}, {"a/b/c", "a/B"}, {"a.txt", "a/b", "a"},
	} {
		if _, err := run(paths...); err == nil || !strings.HasPrefix(err.Error(), "duplicate path in upload: ") {
			t.Errorf("%q: %v", paths, err)
		}
	}
}

func TestEntrySelection(t *testing.T) {
	for _, tc := range []struct {
		paths []string
		entry string
		notes []string
	}{
		{[]string{"INDEX.Md", "a"}, "index.md", []string{}},
		{[]string{"index.jsx", "index.tsx"}, "index.tsx", []string{"Both index.tsx and index.jsx found, using index.tsx."}},
		{[]string{"index.jsx", "index.md", "index.tsx"}, "index.md", []string{"Found index.md, index.tsx and index.jsx, using index.md."}},
		{[]string{"index.html", "index.jsx", "index.md", "index.tsx"}, "index.html",
			[]string{"Found index.html, index.md, index.tsx and index.jsx, using index.html."}},
	} {
		var files []uploadFile
		for _, p := range tc.paths {
			files = append(files, uploadFile{path: p})
		}
		entry, notes, err := selectEntry(SourceZip, files)
		if err != nil || entry != tc.entry || notes == nil || !slices.Equal(notes, tc.notes) {
			t.Errorf("%q: %q, %q, %v", tc.paths, entry, notes, err)
		}
		if !slices.ContainsFunc(files, func(f uploadFile) bool { return f.path == entry }) {
			t.Errorf("%q: no file called %s", tc.paths, entry)
		}
	}
	for _, p := range []string{"index.htm", "sub/index.html", "home.html", "index.t\u017fx"} {
		if _, _, err := selectEntry(SourceZip, []uploadFile{{path: p}}); err == nil ||
			err.Error() != "No index.html, index.md, index.tsx or index.jsx found in this zip" {
			t.Errorf("%q: %v", p, err)
		}
	}
}

func TestZipImport(t *testing.T) {
	f := newFixture(t)
	p := f.zipFile("Bundle.ZIP",
		member{name: "site/", mode: fs.ModeDir | 0o755},
		member{name: "../dropped/"},
		member{name: "site/index.tsx", content: "// @title Chart\n", mode: 0o755},
		plain("site/lib/a.ts", "export const a = 1"),
		plain("site/empty.txt", ""),
		plain("__MACOSX/site/._index.tsx", "junk"),
		plain("site/.DS_Store", "junk"),
	)
	got := f.create(p)
	a := got.Artifact
	if a.Source != SourceZip || a.Kind != KindTSX || a.Entry != "index.tsx" || a.Title != "Chart" ||
		a.OriginName != "Bundle.ZIP" || a.Files != 3 || a.Size != 16+18 {
		t.Errorf("%+v", a)
	}
	files := f.stored(a.ID)
	if len(files) != 3 || files["index.tsx"] != "// @title Chart\n" || files["lib/a.ts"] != "export const a = 1" {
		t.Errorf("stored %q", files)
	}
	// A stored (uncompressed) zip, as the standard writer makes it.
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	out, err := w.CreateHeader(&zip.FileHeader{Name: "index.html", Method: zip.Store})
	if err != nil {
		t.Fatal(err)
	}
	io.WriteString(out, "hello")
	w.Close()
	if got := f.create(f.file("s.zip", b.String())); got.Artifact.Size != 5 {
		t.Errorf("%+v", got.Artifact)
	}
}

func TestZipRefused(t *testing.T) {
	f := newFixture(t)
	index := plain("index.html", "x")
	for _, name := range []string{"../evil", "a/../../evil", "/etc/evil", `..\evil`, "C:/evil", "a//b", "./a", "bad\xffname", ""} {
		f.refused(f.zipFile("t.zip", index, plain(name, "x")), "unsafe path in upload: "+shownPath(name))
	}
	f.refused(f.zipFile("t.zip", index, plain("__MACOSX/../evil", "x")), "unsafe path in upload: __MACOSX/../evil")
	for _, mode := range []fs.FileMode{fs.ModeSymlink | 0o777, fs.ModeNamedPipe | 0o644, fs.ModeDevice | 0o644, fs.ModeSocket | 0o644} {
		f.refused(f.zipFile("t.zip", index, member{name: "link", content: "/etc/passwd", mode: mode}), "symlinks are not allowed: link")
	}
	f.refused(f.zipFile("t.zip", index, plain("a", "1"), plain("A", "2")), "duplicate path in upload: a")
	f.refused(f.zipFile("t.zip", index, plain("a", "1"), plain("a/b", "2")), "duplicate path in upload: a/b")
	f.refused(f.zipFile("empty.zip"), "This zip is empty")
	f.refused(f.zipFile("junk.zip", member{name: "d/"}, plain(".DS_Store", "x")), "This zip is empty")
	f.refused(f.zipFile("none.zip", plain("a.txt", "x")), "No index.html, index.md, index.tsx or index.jsx found in this zip")
	f.refused(f.file("text.zip", "not a zip at all"), "text.zip could not be read as a zip")
	f.refused(f.file("zero.zip", ""), "zero.zip could not be read as a zip")

	broken := "t.zip could not be read as a zip"
	for name, change := range map[string]func(*zip.FileHeader){
		"method":    func(h *zip.FileHeader) { h.Method = 12 },
		"encrypted": func(h *zip.FileHeader) { h.Flags |= 1 },
	} {
		t.Run(name, func(t *testing.T) {
			f.t = t
			f.refused(f.zipFile("t.zip", member{name: "index.html", content: "hello", change: change}), broken)
		})
	}
	// What only reading the content can tell.
	for name, change := range map[string]func(*zip.FileHeader){
		"crc":      func(h *zip.FileHeader) { h.CRC32++ },
		"crc zero": func(h *zip.FileHeader) { h.CRC32 = 0 },
		"shorter":  func(h *zip.FileHeader) { h.UncompressedSize64-- },
		"longer":   func(h *zip.FileHeader) { h.UncompressedSize64++ },
		"cut data": func(h *zip.FileHeader) { h.CompressedSize64 -= 3 },
	} {
		t.Run(name, func(t *testing.T) {
			f.t = t
			p := f.zipFile("t.zip", index, member{name: "data", content: strings.Repeat("hello ", 100), change: change})
			f.refusedByCreate(p, broken)
		})
	}
}

func TestZipLimits(t *testing.T) {
	f := newFixture(t)
	f.limit = limits{bytes: 1000, files: 3}
	tooMany, tooLarge := "too many files (limit 2000)", "upload too large (limit 200 MB)"
	index := plain("index.html", "x")
	f.refused(f.zipFile("t.zip", index, plain("a", ""), plain("b", ""), plain("c", "")), tooMany)
	// Over twice the limit, whatever the entries are.
	var dirs []member
	for i := range 7 {
		dirs = append(dirs, member{name: strconv.Itoa(i) + "/"})
	}
	f.refused(f.zipFile("t.zip", dirs...), tooMany)
	f.create(f.zipFile("junk.zip", index, plain("a", ""), plain("b", ""), plain(".DS_Store", "")))
	clearItems(f)
	f.refused(f.zipFile("t.zip", index, plain("a", strings.Repeat("a", 600)), plain("b", strings.Repeat("b", 600))), tooLarge)
	// A declared size is enough to refuse, whatever the content is.
	f.refused(f.zipFile("t.zip", member{name: "index.html", content: "x",
		change: func(h *zip.FileHeader) { h.UncompressedSize64 = 1 << 62 }}), tooLarge)
	f.refused(f.file("big.zip", strings.Repeat("z", 1001)), tooLarge)
}

// clearItems forgets the artifacts of a successful step.
func clearItems(f *fixture) {
	f.t.Helper()
	if _, err := f.db.Exec("DELETE FROM artifacts"); err != nil {
		f.t.Fatal(err)
	}
	for _, name := range f.names(f.items) {
		if err := os.RemoveAll(filepath.Join(f.items, name)); err != nil {
			f.t.Fatal(err)
		}
	}
}

// A zip bomb at the real limits: a small file that holds more than 200 MiB,
// honest about it or not.
func TestZipBomb(t *testing.T) {
	f := newFixture(t)
	var packed bytes.Buffer
	z, err := flate.NewWriter(&packed, flate.BestSpeed)
	if err != nil {
		t.Fatal(err)
	}
	sum := crc32.NewIEEE()
	chunk := make([]byte, 1<<20)
	const size = 201 << 20
	for range size / len(chunk) {
		z.Write(chunk)
		sum.Write(chunk)
	}
	z.Close()
	bomb := func(declared uint64) string {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		out, err := w.CreateRaw(&zip.FileHeader{Name: "index.html", Method: zip.Deflate, CRC32: sum.Sum32(),
			CompressedSize64: uint64(packed.Len()), UncompressedSize64: declared})
		if err != nil {
			t.Fatal(err)
		}
		out.Write(packed.Bytes())
		w.Close()
		if b.Len() > 2<<20 {
			t.Fatalf("the bomb is %d bytes", b.Len())
		}
		return f.file("bomb.zip", b.String())
	}
	f.refused(bomb(size), "upload too large (limit 200 MB)")
	f.refusedByCreate(bomb(10), "bomb.zip could not be read as a zip")
}

// The list of files of a zip is bounded before it is loaded.
func TestZipHugeDirectory(t *testing.T) {
	f := newFixture(t)
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	extra := string(make([]byte, 60000))
	for i := range maxZipDirectoryBytes/60000 + 5 {
		if _, err := w.CreateRaw(&zip.FileHeader{Name: strconv.Itoa(i), Comment: extra}); err != nil {
			t.Fatal(err)
		}
	}
	w.Close()
	f.refused(f.file("directory.zip", b.String()), "too many files (limit 2000)")
}

func TestInspectResult(t *testing.T) {
	f := newFixture(t)
	files := map[string]string{"index.tsx": "import './b'", "index.jsx": "3", "b.TS": "export {}",
		"c.js": "1", "d.jsx": "2", "data.json": "{}"}
	got, err := f.Inspect(ctx, []string{f.folder("proj", files)})
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != SourceFolder || got.Name != "proj" || got.Kind != KindTSX || got.Entry != "index.tsx" ||
		got.FileCount != 6 || got.Size != 12+9+1+1+2+1 || got.SourcesOmitted {
		t.Errorf("%s", asJSON(t, got))
	}
	if want := []string{"b.TS", "c.js", "d.jsx", "data.json", "index.jsx", "index.tsx"}; !slices.Equal(got.Files, want) {
		t.Errorf("files %q", got.Files)
	}
	var scripts []string
	for _, s := range got.Sources {
		scripts = append(scripts, s.Path)
	}
	if want := []string{"b.TS", "c.js", "d.jsx", "index.jsx", "index.tsx"}; !slices.Equal(scripts, want) {
		t.Errorf("sources %q", scripts)
	}
	if !slices.Equal(got.Notes, []string{"Both index.tsx and index.jsx found, using index.tsx."}) {
		t.Errorf("notes %q", got.Notes)
	}
	f.nothingKept()

	// A zip and a single file; no sources but for TSX, and no null lists.
	got, err = f.Inspect(ctx, []string{f.zipFile("z.zip", plain("index.html", "hi"), plain("a.js", "1"))})
	if err != nil || got.Source != SourceZip || got.Kind != KindHTML || got.Size != 3 || got.Sources == nil || len(got.Sources) != 0 {
		t.Errorf("%s, %v", asJSON(t, got), err)
	}
	got, err = f.Inspect(ctx, []string{f.file("One.JSX", "x")})
	if err != nil || got.Source != SourceFile || got.Entry != "index.jsx" || got.Name != "One.JSX" ||
		!slices.Equal(got.Files, []string{"index.jsx"}) || got.Notes == nil ||
		!slices.Equal(got.Sources, []ArtifactSourceFile{{Path: "index.jsx", Text: "x"}}) {
		t.Errorf("%s, %v", asJSON(t, got), err)
	}
}

func TestInspectBounds(t *testing.T) {
	f := newFixture(t)
	files := map[string]string{"index.html": "x"}
	for i := range 80 {
		files["a"+strconv.Itoa(100+i)] = ""
	}
	got, err := f.Inspect(ctx, []string{f.folder("many", files)})
	if err != nil || got.FileCount != 81 || len(got.Files) != maxTreeFiles {
		t.Fatalf("%d of %d, %v", len(got.Files), got.FileCount, err)
	}
	// The entry is shown though it sorts after the first 60.
	if got.Files[59] != "index.html" || !slices.IsSorted(got.Files) {
		t.Errorf("files %q", got.Files)
	}

	half := strings.Repeat("/", maxSourcesBytes/2)
	for name, extra := range map[string]string{"just": "", "over": "x"} {
		got, err := f.Inspect(ctx, []string{f.zipFile(name+".zip", plain("index.tsx", half), plain("b.ts", half+extra))})
		if err != nil || got.SourcesOmitted != (extra != "") || got.Sources == nil || (len(got.Sources) == 0) != got.SourcesOmitted {
			t.Errorf("%s: %d sources, omitted %t, %v", name, len(got.Sources), got.SourcesOmitted, err)
		}
	}
}
