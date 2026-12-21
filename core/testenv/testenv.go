// Package testenv points every data location at temporary directories, so that
// no test can reach the real ~/.claude, Trash or app data
// (docs/plan/07-tests.md).
package testenv

import (
	"os"
	"path/filepath"
	"testing"
)

// Dirs are the locations Isolate set. Only Home exists on disk.
type Dirs struct {
	Root      string
	Home      string
	Data      string
	Sessions  string
	Trash     string
	Artifacts string
	DB        string
	Config    string
	// DevinSessions is a Devin CLI sessions database that no test reaches
	// unless it creates one; DevinViewerDB is the app's database for Devin.
	DevinSessions string
	DevinViewerDB string
}

// Isolate sets HOME and every CCV_ and CC_ location variable to paths under a
// temporary directory for the rest of the test.
func Isolate(t testing.TB) Dirs {
	t.Helper()
	root := t.TempDir()
	d := Dirs{
		Root:          root,
		Home:          filepath.Join(root, "home"),
		Data:          filepath.Join(root, "data"),
		Sessions:      filepath.Join(root, "sessions"),
		Trash:         filepath.Join(root, "trash"),
		Artifacts:     filepath.Join(root, "artifacts"),
		DB:            filepath.Join(root, "data", "ccviewer.sqlite"),
		Config:        filepath.Join(root, "config.yaml"),
		DevinSessions: filepath.Join(root, "devin", "sessions.db"),
		DevinViewerDB: filepath.Join(root, "data", "ccviewer-devin.sqlite"),
	}
	if err := os.Mkdir(d.Home, 0o700); err != nil {
		t.Fatal(err)
	}
	for name, value := range map[string]string{
		"HOME":               d.Home,
		"USERPROFILE":        d.Home,
		"CCV_DATA_DIR":       d.Data,
		"CC_SESSIONS_DIR":    d.Sessions,
		"CC_TRASH_DIR":       d.Trash,
		"CC_ARTIFACTS_DIR":   d.Artifacts,
		"CC_VIEWER_DB":       d.DB,
		"CC_DEVIN_DB":        d.DevinSessions,
		"CC_DEVIN_VIEWER_DB": d.DevinViewerDB,
		"CCV_CONFIG":         d.Config,
		"CCV_CLAUDE_PATH":    "",
		"CC_INSIGHT_MODEL":   "",
	} {
		t.Setenv(name, value)
	}
	return d
}
