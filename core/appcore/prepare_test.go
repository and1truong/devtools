package appcore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"devtools/core/sessions"
	"devtools/core/testenv"
	"devtools/core/tsxvendor/tsxvendortest"
)

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// dataDirEnv is an Env whose data directory is dir, with the database and the
// artifacts inside it. The rest of the environment is the real one, which
// testenv.Isolate points at temporary directories.
func dataDirEnv(t *testing.T, d testenv.Dirs, dir string, env map[string]string) Env {
	t.Helper()
	return Env{
		Getenv: func(name string) string {
			if value, ok := env[name]; ok {
				return value
			}
			switch name {
			case "CCV_DATA_DIR":
				return dir
			case "CC_VIEWER_DB", "CC_DEVIN_VIEWER_DB", "CC_ARTIFACTS_DIR":
				return ""
			}
			return os.Getenv(name)
		},
		Home:     func() (string, error) { return d.Home, nil },
		UserData: func() (string, error) { return filepath.Join(d.Root, "system-data"), nil },
		Vendor:   tsxvendortest.Bundle(),
	}
}

// closeDeps is what a program does when it quits.
func closeDeps(t *testing.T, deps *Deps) {
	t.Helper()
	if err := deps.Close(); err != nil {
		t.Error(err)
	}
	if err := deps.Locks.Close(); err != nil {
		t.Error(err)
	}
}

func mustPrepare(t *testing.T, env Env) *Deps {
	t.Helper()
	deps, err := Prepare(context.Background(), env)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeDeps(t, deps) })
	return deps
}

func wantInUse(t *testing.T, env Env, what string) {
	t.Helper()
	deps, err := Prepare(context.Background(), env)
	if err == nil {
		deps.Close()
		deps.Locks.Close()
		t.Fatalf("a shared %s was accepted", what)
	}
	if !errors.Is(err, ErrLocked) {
		t.Errorf("error = %v, does not wrap ErrLocked", err)
	}
	if !strings.Contains(err.Error(), what) || !strings.Contains(err.Error(), "in use by another CC Viewer") {
		t.Errorf("error = %v", err)
	}
}

func TestPrepareLocksTheDataDir(t *testing.T) {
	d := testenv.Isolate(t)
	env := dataDirEnv(t, d, d.Data, nil)
	first := mustPrepare(t, env)

	// Staging of a running instance must survive a second one.
	importing := filepath.Join(first.Config.ArtifactsDir, "staging", "half", "index.html")
	write(t, importing, "x")
	wantInUse(t, env, "data directory")
	if _, err := os.Stat(importing); err != nil {
		t.Error(err)
	}

	// Released on shutdown; the lock file stays and means nothing.
	closeDeps(t, first)
	mustPrepare(t, env)
}

func TestPrepareTwoDataDirs(t *testing.T) {
	d := testenv.Isolate(t)
	mustPrepare(t, dataDirEnv(t, d, d.Data, nil))
	mustPrepare(t, dataDirEnv(t, d, filepath.Join(d.Root, "other"), nil))
}

// Two data directories must not share a database or artifacts either.
func TestPrepareLocksSharedLocations(t *testing.T) {
	d := testenv.Isolate(t)
	first := mustPrepare(t, dataDirEnv(t, d, d.Data, nil))
	for _, c := range []struct{ name, value, what string }{
		{"CC_VIEWER_DB", first.Config.DBPath, "database"},
		{"CC_DEVIN_VIEWER_DB", first.Config.DevinViewerDB, "Devin database"},
		{"CC_ARTIFACTS_DIR", first.Config.ArtifactsDir, "artifact directory"},
	} {
		other := filepath.Join(d.Root, c.name)
		wantInUse(t, dataDirEnv(t, d, other, map[string]string{c.name: c.value}), c.what)
		// The failed attempt holds nothing.
		mustPrepare(t, dataDirEnv(t, d, other, nil))
	}
}

// Without a configured directory, files go to the system's trash. The mover is
// only looked at here, never called.
func TestSystemTrashByDefault(t *testing.T) {
	system := sessions.MoverFunc(func(string) error { return nil })
	got, err := sessionTrash("", system)
	if _, ok := got.(sessions.MoverFunc); !ok || err != nil {
		t.Errorf("mover = %T, %v", got, err)
	}
	// With neither there is nothing to move a session with.
	if got, err := sessionTrash("", nil); err == nil || got != nil {
		t.Errorf("no mover: %T, %v", got, err)
	}
}

// The configured directory takes what is trashed: nothing in a test may reach
// the system's trash.
func TestPrepareTrashDirectoryWins(t *testing.T) {
	trash := t.TempDir()
	got, err := sessionTrash(trash, sessions.MoverFunc(func(string) error { return errors.New("the system's trash was used") }))
	if _, ok := got.(*sessions.DirMover); !ok || err != nil {
		t.Fatalf("with a trash directory: %T, %v", got, err)
	}
}

// A trash directory is configured by testenv.Isolate, so no system trash is
// needed; without either, Prepare refuses.
func TestPrepareWithoutAnyTrash(t *testing.T) {
	d := testenv.Isolate(t)
	mustPrepare(t, dataDirEnv(t, d, d.Data, nil))
	env := dataDirEnv(t, d, filepath.Join(d.Root, "bare"), map[string]string{"CC_TRASH_DIR": ""})
	if deps, err := Prepare(context.Background(), env); err == nil {
		closeDeps(t, deps)
		t.Error("a program with no trash at all was accepted")
	}
}
