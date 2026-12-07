package main

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ccviewer/internal/app"
	"ccviewer/internal/testenv"
)

// fakeHost records what the startup sequence does instead of doing it. The
// environment is the real one, which testenv.Isolate points at temporary
// directories.
type fakeHost struct {
	events []string
	second bool // another instance already runs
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
		getenv:   os.Getenv,
		home:     func() (string, error) { return d.Home, nil },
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
	t.Cleanup(func() { closeStore(holder) })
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

	if want := []string{"lock", "window"}; !slices.Equal(f.events, want) {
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
	if err := deps.Store.DB().QueryRow("PRAGMA user_version").Scan(&version); err != nil || version != 2 {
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
	f := &fakeHost{second: true}
	holder := run(t, d, f)

	if want := []string{"lock", "quit"}; !slices.Equal(f.events, want) {
		t.Errorf("events = %v, want %v", f.events, want)
	}
	if _, err := holder.Get(); err == nil {
		t.Error("dependencies were published")
	}
	if _, err := os.Stat(d.Data); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the second instance touched the data directory: %v", err)
	}
}

func TestStartupFatal(t *testing.T) {
	fakeKey := "sk-ant-" + "api03-notARealKey"
	cases := []struct {
		name    string
		arrange func(t *testing.T, d testenv.Dirs)
		want    []string
	}{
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
				if _, err := db.Exec("PRAGMA user_version = 3"); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"database schema 3 is newer than this app (2)"},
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
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := testenv.Isolate(t)
			c.arrange(t, d)
			f := &fakeHost{}
			holder := run(t, d, f)

			if want := []string{"lock", "dialog", "exit"}; !slices.Equal(f.events, want) {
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
