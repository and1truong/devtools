//go:build smoke

// Package smoke holds the one test that calls a model: it runs the Claude Code
// CLI of this machine, signed in as the user left it, on an invented session
// (docs/plan/06-slices.md S6b). It costs one Haiku call and runs only when
// asked: make smoke-claude.
//
// Its only access to ~/.claude is os.Stat of one path named after its own
// temporary directory. It deletes nothing there.
package smoke

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"ccviewer/internal/insights"
	"ccviewer/internal/projects"
	"ccviewer/internal/sessions"
	"ccviewer/internal/store"
)

// finderEnvironment leaves the process, and so claude, with what an app opened
// from the Finder has: no shell PATH and no variable of a terminal or of a
// Claude Code session this test may run in.
func finderEnvironment(t *testing.T) {
	t.Helper()
	kept := map[string]string{"PATH": "/usr/bin:/bin:/usr/sbin:/sbin"}
	for _, name := range []string{"HOME", "USER", "LOGNAME", "TMPDIR"} {
		value := os.Getenv(name)
		if value == "" {
			t.Fatalf("%s is not set", name)
		}
		kept[name] = value
	}
	os.Clearenv()
	for name, value := range kept {
		if err := os.Setenv(name, value); err != nil {
			t.Fatal(err)
		}
	}
}

func TestClaudeSmoke(t *testing.T) {
	if os.Getenv("CCV_SMOKE_CLAUDE") != "1" {
		t.Skip("calls a model: set CCV_SMOKE_CLAUDE=1 (make smoke-claude)")
	}
	finderEnvironment(t)
	home := os.Getenv("HOME")

	// T, the working directory of the run. Its links are resolved (/var is one
	// on macOS): claude names a project after the directory it finds itself in.
	made, err := os.MkdirTemp("", "ccv-smoke-*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(made) })
	work, err := filepath.EvalSymlinks(made)
	if err != nil {
		t.Fatal(err)
	}
	// Where claude would keep a transcript of the run.
	persisted := filepath.Join(home, ".claude", "projects",
		regexp.MustCompile(`[^A-Za-z0-9]`).ReplaceAllString(work, "-"))
	if _, err := os.Stat(persisted); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("before the run, %s: %v, want it not to exist", persisted, err)
	}

	// The app's own services, over a copy of the invented session.
	data := t.TempDir()
	invented, err := os.ReadFile(filepath.Join("testdata", "invented.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	const file = "-Users-demo-work-toy-calculator/invented.jsonl"
	root := filepath.Join(data, "sessions")
	if err := os.MkdirAll(filepath.Dir(filepath.Join(root, file)), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, file), invented, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
	defer cancel()
	db, err := store.Open(ctx, filepath.Join(data, "ccviewer.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	list := sessions.New(root, db.DB(), sessions.NewDirMover(filepath.Join(data, "trash")))
	// No ClaudePath: claude is found as the app finds it (decision C2).
	service := insights.New(db.DB(), list, projects.New(db.DB(), list.ProjectRefs), insights.Options{Model: "haiku"})
	t.Cleanup(service.Close)
	var output []byte
	service.SmokeHooks(work, func(stdout []byte) { output = slices.Clone(stdout) })

	// Looks claude up and checks its flags; sends nothing.
	status, err := service.Status(ctx, false)
	if err != nil || !status.ClaudeAvailable {
		t.Fatalf("status = %+v, %v", status, err)
	}
	t.Logf("status: %+v", status)

	started := time.Now()
	got, err := service.Create(ctx, file, insights.KindSummary)
	t.Logf("the call took %v", time.Since(started).Round(time.Millisecond))

	// Whatever came of the call, it must have left no transcript behind.
	if _, serr := os.Stat(persisted); !errors.Is(serr, fs.ErrNotExist) {
		t.Errorf("after the run, %s: %v, want it not to exist (not deleted: the user decides)", persisted, serr)
	} else {
		t.Logf("no persistence: %s does not exist before or after", persisted)
	}

	keys := resultKeys(t, output)
	t.Logf("top-level keys of the output: %s", strings.Join(keys, ", "))
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	for _, key := range []string{"type", "subtype", "is_error", "result", "modelUsage"} {
		if !slices.Contains(keys, key) {
			t.Errorf("the output has no %q", key)
		}
	}
	// The model alias with the id the CLI reported for it.
	t.Logf("model: %s", got.Model)
	if !strings.HasPrefix(got.Model, "haiku (claude-haiku-") {
		t.Errorf("model = %q", got.Model)
	}
	t.Logf("content:\n%s", got.Content)
	if !strings.HasPrefix(got.Content, "TL;DR:") {
		t.Error("the first line does not start with TL;DR:")
	}
	if got.Suggest == nil {
		t.Fatal("no SUGGEST: line that parses")
	}
	suggestion, err := json.Marshal(got.Suggest)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("suggestion: %s", suggestion)
}

// resultKeys are the names, never the values, of the fields of the result
// object: the output itself, or the last of a list of messages.
func resultKeys(t *testing.T, output []byte) []string {
	t.Helper()
	var object map[string]json.RawMessage
	if json.Unmarshal(output, &object) != nil {
		var list []map[string]json.RawMessage
		if json.Unmarshal(output, &list) != nil || len(list) == 0 {
			t.Logf("the output (%d bytes) is neither an object nor a list", len(output))
			return nil
		}
		t.Logf("the output is a list of %d messages", len(list))
		object = list[len(list)-1]
	}
	return slices.Sorted(maps.Keys(object))
}
