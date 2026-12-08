package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/egoist/mygo"

	"ccviewer/internal/app"
	"ccviewer/internal/store"
	"ccviewer/internal/testenv"
	"ccviewer/internal/tsxvendor/tsxvendortest"
)

// fakeHost records what the startup sequence does instead of doing it. The
// environment is the real one, which testenv.Isolate points at temporary
// directories.
type fakeHost struct {
	events []string
	second bool  // another instance already runs
	vendor fs.FS // nil is a bundle that passes the check
	title  string
	detail string
}

func (f *fakeHost) ShowError(title, detail string) {
	f.events = append(f.events, "dialog")
	f.title, f.detail = title, detail
}

func (f *fakeHost) host(t *testing.T, d testenv.Dirs, holder *app.Holder) host {
	t.Helper()
	return host{
		getenv: os.Getenv,
		home:   func() (string, error) { return d.Home, nil },
		vendor: func() fs.FS {
			if f.vendor != nil {
				return f.vendor
			}
			return tsxvendortest.Bundle()
		},
		userData: func() (string, error) { return filepath.Join(d.Root, "system-data"), nil },
		logDir:   func() (string, error) { return filepath.Join(d.Root, "logs"), nil },
		singleInstance: func() bool {
			f.events = append(f.events, "lock")
			return !f.second
		},
		dialog: f,
		openMainWindow: func() {
			if _, err := holder.Get(); err != nil {
				t.Error("window opened before the services were live")
			}
			f.events = append(f.events, "window")
		},
		quit: func() { f.events = append(f.events, "quit") },
		exit: func(code int) {
			if code != 1 {
				t.Errorf("exit code %d", code)
			}
			f.events = append(f.events, "exit")
		},
	}
}

func run(t *testing.T, d testenv.Dirs, f *fakeHost) *app.Holder {
	t.Helper()
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	holder := &app.Holder{}
	startup(context.Background(), f.host(t, d, holder), holder)
	t.Cleanup(func() { shutdown(holder) })
	return holder
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func wantMode(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Error(err)
		return
	}
	if got := info.Mode().Perm(); got != mode {
		t.Errorf("%s has mode %o, want %o", path, got, mode)
	}
}

func TestStartup(t *testing.T) {
	d := testenv.Isolate(t)
	// Leftovers in staging go, including a link whose target must survive;
	// items stay.
	precious := filepath.Join(d.Root, "precious", "keep.txt")
	write(t, precious, "keep")
	write(t, filepath.Join(d.Artifacts, "staging", "half", "index.html"), "x")
	if err := os.Symlink(filepath.Dir(precious), filepath.Join(d.Artifacts, "staging", "link")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(d.Artifacts, "items", "a", "index.html"), "x")
	if err := os.Chmod(d.Artifacts, 0o755); err != nil {
		t.Fatal(err)
	}

	f := &fakeHost{}
	holder := run(t, d, f)

	// No single-instance lock: the data directory is overridden.
	if want := []string{"window"}; !slices.Equal(f.events, want) {
		t.Fatalf("events = %v (%s), want %v", f.events, f.detail, want)
	}
	deps, err := holder.Get()
	if err != nil {
		t.Fatal(err)
	}
	if deps.Config.DataDir != d.Data || deps.Config.DBPath != d.DB {
		t.Errorf("config = %+v", deps.Config)
	}
	var version int
	if err := deps.Store.DB().QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 4 {
		t.Errorf("schema version %d, %v", version, err)
	}
	// Preparing the sessions service reads nothing and creates nothing: the
	// check of the sessions root below covers it too.
	if deps.Sessions == nil || deps.Projects == nil {
		t.Fatalf("services = %+v", deps)
	}
	if list, err := deps.Projects.List(context.Background()); err != nil || len(list) != 0 {
		t.Errorf("projects = %+v, %v", list, err)
	}
	// What a TSX artifact may import is what the vendor bundle holds.
	if list, err := deps.Artifacts.List(context.Background()); err != nil || !slices.Equal(list.TSXModules, tsxvendortest.Modules) {
		t.Errorf("TSX modules = %v, %v", list.TSXModules, err)
	}
	for _, dir := range []string{d.Data, d.Artifacts, filepath.Join(d.Artifacts, "staging")} {
		wantMode(t, dir, 0o700)
	}
	entries, err := os.ReadDir(filepath.Join(d.Artifacts, "staging"))
	if err != nil || len(entries) != 0 {
		t.Errorf("staging holds %v, %v", entries, err)
	}
	for _, kept := range []string{precious, filepath.Join(d.Artifacts, "items", "a", "index.html")} {
		if _, err := os.Stat(kept); err != nil {
			t.Error(err)
		}
	}
	// The sessions root is only read, never created.
	if _, err := os.Stat(d.Sessions); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("sessions root: %v", err)
	}
}

// R12: the hosts of artifacts stay the same from one run to the next.
func TestStartupKeepsOriginKey(t *testing.T) {
	d := testenv.Isolate(t)
	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	var hosts []string
	for range 2 {
		f := &fakeHost{}
		holder := &app.Holder{}
		startup(context.Background(), f.host(t, d, holder), holder)
		source, ready := holder.ArtifactSource()
		if !ready {
			t.Fatalf("not started: %s", f.detail)
		}
		hosts = append(hosts, source.Key.Host("demo"))
		// Releases the database and the locks for the next run.
		shutdown(holder)
	}
	if hosts[0] != hosts[1] {
		t.Errorf("the host changed across a restart: %v", hosts)
	}
}

// Session tags an earlier build recorded decomposed (NFD) are composed at start.
func TestStartupNormalizesStoredTags(t *testing.T) {
	d := testenv.Isolate(t)
	db, err := store.Open(t.Context(), d.DB)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.DB().Exec("INSERT INTO session_tags (session_id, tag) VALUES ('s', ?)", "ba\u0301o")
	if err := errors.Join(err, db.Close()); err != nil {
		t.Fatal(err)
	}
	deps, err := run(t, d, &fakeHost{}).Get()
	if err != nil {
		t.Fatal(err)
	}
	var tag string
	if err := deps.Store.DB().QueryRow("SELECT tag FROM session_tags").Scan(&tag); err != nil || tag != "b\u00e1o" {
		t.Errorf("tag = %+q, %v", tag, err)
	}
}

// A database that refuses the rewrite of old tags: the app starts all the same,
// leaves them and records why, with tokens masked.
func TestStartupWhenTagsCannotBeNormalized(t *testing.T) {
	d := testenv.Isolate(t)
	db, err := store.Open(t.Context(), d.DB)
	if err != nil {
		t.Fatal(err)
	}
	_, insert := db.DB().Exec("INSERT INTO session_tags (session_id, tag) VALUES ('s', ?)", "ba\u0301o")
	_, trigger := db.DB().Exec(`CREATE TRIGGER refuse BEFORE DELETE ON session_tags
		BEGIN SELECT RAISE(ABORT, 'disk is full sk-ant-fake0123'); END`)
	if err := errors.Join(insert, trigger, db.Close()); err != nil {
		t.Fatal(err)
	}
	f := &fakeHost{}
	deps, err := run(t, d, f).Get()
	if err != nil {
		t.Fatalf("not started: %v: %s", err, f.detail)
	}
	if want := []string{"window"}; !slices.Equal(f.events, want) {
		t.Errorf("events = %v, want %v", f.events, want)
	}
	var tags string
	if err := deps.Store.DB().QueryRow("SELECT group_concat(tag) FROM session_tags").Scan(&tags); err != nil || tags != "ba\u0301o" {
		t.Errorf("tags = %+q, %v", tags, err)
	}
	logged, err := os.ReadFile(filepath.Join(d.Root, "logs", "ccviewer.log"))
	if err != nil {
		t.Fatal(err)
	}
	if line := string(logged); !strings.Contains(line, "session tags not normalized: ") ||
		!strings.Contains(line, "disk is full ***") || strings.Contains(line, "fake0123") {
		t.Errorf("log = %q", line)
	}
}

func TestStartupDefaultLocations(t *testing.T) {
	d := testenv.Isolate(t)
	for _, name := range []string{"CCV_DATA_DIR", "CC_VIEWER_DB", "CC_ARTIFACTS_DIR", "CCV_CONFIG"} {
		t.Setenv(name, "")
	}
	data := filepath.Join(d.Root, "system-data")
	// MyGo creates its user data directory readable by others.
	if err := os.Mkdir(data, 0o755); err != nil {
		t.Fatal(err)
	}
	f := &fakeHost{}
	run(t, d, f)

	if want := []string{"lock", "window"}; !slices.Equal(f.events, want) {
		t.Fatalf("events = %v (%s), want %v", f.events, f.detail, want)
	}
	wantMode(t, data, 0o700)
	wantMode(t, filepath.Join(data, "ccviewer.sqlite"), 0o600)
	wantMode(t, filepath.Join(data, "artifacts", "items"), 0o700)
	wantMode(t, filepath.Join(data, "artifacts", "staging"), 0o700)
}

func TestStartupSecondInstance(t *testing.T) {
	d := testenv.Isolate(t)
	// Only the default data directory has a single instance.
	t.Setenv("CCV_DATA_DIR", "")
	f := &fakeHost{second: true}
	holder := run(t, d, f)

	if want := []string{"lock", "quit"}; !slices.Equal(f.events, want) {
		t.Errorf("events = %v, want %v", f.events, want)
	}
	if _, err := holder.Get(); err == nil {
		t.Error("dependencies were published")
	}
	if _, err := os.Stat(filepath.Join(d.Root, "system-data")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the second instance touched the data directory: %v", err)
	}
}

// brokenWrapper is a bundle whose files are as listed but whose wrapper page
// has nowhere to put the title.
func brokenWrapper() fs.FS {
	contents := tsxvendortest.Contents()
	contents["wrapper.html"] = strings.Replace(tsxvendortest.Wrapper, "__ART_TITLE__", "", 1)
	return tsxvendortest.FS(contents, tsxvendortest.Manifest(contents))
}

func TestStartupFatal(t *testing.T) {
	fakeKey := "sk-ant-" + "api03-notARealKey"
	cases := []struct {
		name    string
		arrange func(t *testing.T, d testenv.Dirs)
		vendor  fs.FS
		want    []string
	}{
		{
			name: "relative data directory",
			arrange: func(t *testing.T, d testenv.Dirs) {
				// Should it be accepted after all, it lands in a temp dir.
				t.Chdir(d.Root)
				t.Setenv("CCV_DATA_DIR", "data")
			},
			want: []string{"CCV_DATA_DIR must be an absolute path"},
		},
		{
			name: "unknown config key",
			arrange: func(t *testing.T, d testenv.Dirs) {
				write(t, d.Config, "prompts:\n  sumary: x\n")
			},
			want: []string{"sumary"},
		},
		{
			name: "config syntax error",
			arrange: func(t *testing.T, d testenv.Dirs) {
				write(t, d.Config, "prompts: [\n")
			},
			want: []string{"yaml"},
		},
		{
			name: "newer database",
			arrange: func(t *testing.T, d testenv.Dirs) {
				write(t, d.DB, "")
				db, err := sql.Open("sqlite", d.DB)
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()
				if _, err := db.Exec("PRAGMA user_version = 5"); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"database schema 5 is newer than this app (4)"},
		},
		{
			name: "artifact directory cannot be created, and the message is redacted",
			arrange: func(t *testing.T, d testenv.Dirs) {
				file := filepath.Join(d.Root, "file")
				write(t, file, "x")
				t.Setenv("CC_ARTIFACTS_DIR", filepath.Join(file, fakeKey))
			},
			want: []string{"artifact directory", "***"},
		},
		{
			name:    "broken wrapper page",
			arrange: func(*testing.T, testenv.Dirs) {},
			vendor:  brokenWrapper(),
			want:    []string{"TSX vendor bundle", "wrapper.html", "__ART_TITLE__"},
		},
		{
			name:    "no vendor bundle",
			arrange: func(*testing.T, testenv.Dirs) {},
			vendor:  fstest.MapFS{},
			want:    []string{"TSX vendor bundle", "make vendor"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := testenv.Isolate(t)
			c.arrange(t, d)
			f := &fakeHost{vendor: c.vendor}
			holder := run(t, d, f)

			if want := []string{"dialog", "exit"}; !slices.Equal(f.events, want) {
				t.Fatalf("events = %v, want %v", f.events, want)
			}
			if _, err := holder.Get(); err == nil {
				t.Error("dependencies were published")
			}
			if f.title != "CC Viewer could not start" {
				t.Errorf("title = %q", f.title)
			}
			logged, err := os.ReadFile(filepath.Join(d.Root, "logs", "ccviewer.log"))
			if err != nil {
				t.Fatal(err)
			}
			for _, text := range []string{f.detail, string(logged)} {
				for _, want := range c.want {
					if !strings.Contains(text, want) {
						t.Errorf("%q does not contain %q", text, want)
					}
				}
				if strings.Contains(text, "notARealKey") {
					t.Errorf("a token was shown: %q", text)
				}
			}
		})
	}
}

// The real MyGo paths, as main() sets them: the fatal log of a run with
// CCV_DATA_DIR goes under it, not to the app's log directory.
func TestFatalLogUnderOverriddenDataDir(t *testing.T) {
	d := testenv.Isolate(t) // HOME too, should the override not take
	write(t, d.Config, "unknown_key: 1\n")
	isolatePaths(os.Getenv, mygo.App.SetPath)
	t.Cleanup(func() {
		for _, name := range []mygo.PathName{mygo.PathUserData, mygo.PathLogs, mygo.PathCache} {
			mygo.App.SetPath(name, "")
		}
	})
	for name, want := range map[mygo.PathName]string{
		mygo.PathUserData: d.Data,
		mygo.PathLogs:     filepath.Join(d.Data, "logs"),
		mygo.PathCache:    filepath.Join(d.Data, "cache"),
	} {
		if got, err := mygo.App.Path(name); err != nil || got != want {
			t.Errorf("%s = %q, %v, want %q", name, got, err, want)
		}
	}

	log.SetOutput(io.Discard)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	f := &fakeHost{}
	holder := &app.Holder{}
	h := f.host(t, d, holder)
	h.logDir = nativeHost(app.NewWindows(true)).logDir
	startup(context.Background(), h, holder)

	logged, err := os.ReadFile(filepath.Join(d.Data, "logs", "ccviewer.log"))
	if err != nil || !strings.Contains(string(logged), "unknown_key") {
		t.Errorf("log = %q, %v", logged, err)
	}
}

func TestIsolatePathsKeepsDefaults(t *testing.T) {
	for _, value := range []string{"", "  ", filepath.Join("relative", "data")} {
		isolatePaths(func(string) string { return value }, func(name mygo.PathName, path string) {
			t.Errorf("CCV_DATA_DIR=%q moved %s to %q", value, name, path)
		})
	}
}

// dataDirHost is a host whose data directory is dir, with the database and the
// artifacts inside it.
func dataDirHost(t *testing.T, d testenv.Dirs, dir string, env map[string]string) host {
	t.Helper()
	h := (&fakeHost{}).host(t, d, &app.Holder{})
	h.getenv = func(name string) string {
		if value, ok := env[name]; ok {
			return value
		}
		switch name {
		case "CCV_DATA_DIR":
			return dir
		case "CC_VIEWER_DB", "CC_ARTIFACTS_DIR":
			return ""
		}
		return os.Getenv(name)
	}
	return h
}

func mustPrepare(t *testing.T, h host) *app.Deps {
	t.Helper()
	deps, err := prepare(context.Background(), h)
	if err != nil {
		t.Fatal(err)
	}
	holder := &app.Holder{}
	holder.Publish(deps)
	t.Cleanup(func() { shutdown(holder) })
	return deps
}

func wantInUse(t *testing.T, h host, what string) {
	t.Helper()
	deps, err := prepare(context.Background(), h)
	if err == nil {
		deps.Store.Close()
		deps.Locks.Close()
		t.Fatalf("a shared %s was accepted", what)
	}
	if !strings.Contains(err.Error(), what) || !strings.Contains(err.Error(), "in use by another CC Viewer") {
		t.Errorf("error = %v", err)
	}
}

func TestPrepareLocksTheDataDir(t *testing.T) {
	d := testenv.Isolate(t)
	h := dataDirHost(t, d, d.Data, nil)
	first := mustPrepare(t, h)

	// Staging of a running instance must survive a second one.
	importing := filepath.Join(first.Config.ArtifactsDir, "staging", "half", "index.html")
	write(t, importing, "x")
	wantInUse(t, h, "data directory")
	if _, err := os.Stat(importing); err != nil {
		t.Error(err)
	}

	// Released on shutdown; the lock file stays and means nothing.
	holder := &app.Holder{}
	holder.Publish(first)
	shutdown(holder)
	mustPrepare(t, h)
}

func TestPrepareTwoDataDirs(t *testing.T) {
	d := testenv.Isolate(t)
	mustPrepare(t, dataDirHost(t, d, d.Data, nil))
	mustPrepare(t, dataDirHost(t, d, filepath.Join(d.Root, "other"), nil))
}

// Two data directories must not share a database or artifacts either.
func TestPrepareLocksSharedLocations(t *testing.T) {
	d := testenv.Isolate(t)
	first := mustPrepare(t, dataDirHost(t, d, d.Data, nil))
	for _, c := range []struct{ name, value, what string }{
		{"CC_VIEWER_DB", first.Config.DBPath, "database"},
		{"CC_ARTIFACTS_DIR", first.Config.ArtifactsDir, "artifact directory"},
	} {
		other := filepath.Join(d.Root, c.name)
		wantInUse(t, dataDirHost(t, d, other, map[string]string{c.name: c.value}), c.what)
		// The failed attempt holds nothing.
		mustPrepare(t, dataDirHost(t, d, other, nil))
	}
}
