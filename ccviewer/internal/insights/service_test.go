package insights

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"ccviewer/internal/config"
	"ccviewer/internal/projects"
	"ccviewer/internal/sessions"
	"ccviewer/internal/store"
	"ccviewer/internal/testenv"
)

const (
	id    = "11111111-1111-4111-8111-111111111111"
	other = "22222222-2222-4222-8222-222222222222"
	file  = "p/" + id + ".jsonl"
)

// env is a service over temporary sessions that runs the fake claude.
type env struct {
	*Service
	t      *testing.T
	claude claude
	dirs   testenv.Dirs
	list   *sessions.Service
	names  *projects.Service
}

func newEnv(t *testing.T) env {
	t.Helper()
	c, d := fakeClaude(t)
	write(t, filepath.Join(d.Sessions, file),
		`{"type":"user","uuid":"u1","cwd":"/w/garden","timestamp":"2026-05-04T09:30:00Z","message":{"content":"plant the beans"}}`,
		`{"type":"assistant","uuid":"a1","message":{"id":"m1","model":"claude-x","content":[{"type":"text","text":"Planted."}]}}`)
	write(t, filepath.Join(d.Sessions, "p", other+".jsonl"),
		`{"type":"user","uuid":"u2","cwd":"/w/shed","message":{"content":"paint the shed"}}`)
	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	list := sessions.New(d.Sessions, db.DB(), sessions.NewDirMover(d.Trash))
	names := projects.New(db.DB(), list.ProjectRefs)
	s := New(db.DB(), list, names, Options{ClaudePath: c.path, Model: "haiku"})
	s.runner.systemDirs = nil
	t.Cleanup(s.Close)
	return env{Service: s, t: t, claude: c, dirs: d, list: list, names: names}
}

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// row is the list row of the session.
func (e env) row() sessions.Row {
	e.t.Helper()
	list, err := e.list.List(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, r := range list.Sessions {
		if r.ID == id {
			return r
		}
	}
	e.t.Fatal("the session is not listed")
	return sessions.Row{}
}

func (e env) create(kind string) Insight {
	e.t.Helper()
	in, err := e.Create(ctx, file, kind)
	if err != nil {
		e.t.Fatal(err)
	}
	return in
}

func (e env) get() []Insight {
	e.t.Helper()
	got, err := e.Get(ctx, file)
	if err != nil {
		e.t.Fatal(err)
	}
	return got.Insights
}

func (e env) suggests(json string) {
	e.t.Setenv("FAKE_CLAUDE_ANSWER", "TL;DR: Beans planted.\n\n## Done\n- beans\nSUGGEST: "+json)
}

func TestCreateAndGet(t *testing.T) {
	e := newEnv(t)

	empty, err := e.Get(ctx, file)
	if err != nil {
		t.Fatal(err)
	}
	if data, _ := json.Marshal(empty); string(data) != `{"insights":[],"kinds":["learnings","summary"]}` {
		t.Errorf("nothing stored = %s", data)
	}

	info, err := os.Stat(filepath.Join(e.dirs.Sessions, file))
	if err != nil {
		t.Fatal(err)
	}
	before := time.Now().Unix()
	e.suggests(`{"title":"Beans","project":"Allotment","tags":["soil"],"reason":"it is about beans"}`)
	made := e.create(KindSummary)
	known := false
	want := Insight{
		Kind:    KindSummary,
		Content: "TL;DR: Beans planted.\n\n## Done\n- beans",
		Model:   "haiku (claude-test-1)",
		SrcSize: info.Size(),
		SrcMod:  info.ModTime().UnixMilli(),
		Suggest: &Suggestion{Title: "Beans", Project: "Allotment", Tags: []string{"soil"},
			Reason: "it is about beans", ProjectKnown: &known},
		CreatedAt: made.CreatedAt,
	}
	if !reflect.DeepEqual(made, want) || made.CreatedAt < before || made.CreatedAt > time.Now().Unix() {
		t.Errorf("made = %+v", made)
	}
	if got := e.get(); !reflect.DeepEqual(got, []Insight{want}) {
		t.Errorf("stored = %+v", got)
	}
	data, _ := json.Marshal(want)
	for _, field := range []string{`"srcSize"`, `"srcMod"`, `"createdAt"`, `"suggest"`, `"projectKnown":false`} {
		if !strings.Contains(string(data), field) {
			t.Errorf("%s missing in %s", field, data)
		}
	}
	if strings.Contains(string(data), "suggestState") {
		t.Errorf("a pending state is shown: %s", data)
	}
	// projectKnown is not stored.
	var stored string
	if err := e.db.QueryRow("SELECT suggest_json FROM insights").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "projectKnown") {
		t.Errorf("stored suggestion = %s", stored)
	}

	// What was sent: the marker, the instruction, the names there are and the
	// transcript contract.
	sent := e.claude.calls()[0].Stdin
	for _, part := range []string{
		"<!-- ccviewer-insight -->\n" + defaultSummary + "\n\n" + defaultSuggest,
		"\nKnown projects: garden, shed\nKnown tags: (none)\n",
		"<transcript>\n## User (2026-05-04 09:30 UTC)\nplant the beans\n\n## Assistant\nPlanted.\n</transcript>\n",
	} {
		if !strings.Contains(sent, part) {
			t.Errorf("prompt misses %q:\n%s", part, sent)
		}
	}

	row := e.row()
	if !row.HasSummary || row.SummaryStale || !row.SuggestionPending || row.TLDR != "Beans planted." {
		t.Errorf("row = %+v", row)
	}
	// A change of the session file, and only that, makes it stale.
	write(t, filepath.Join(e.dirs.Sessions, file),
		`{"type":"user","uuid":"u1","cwd":"/w/garden","message":{"content":"plant the peas"}}`)
	if got := e.get()[0]; got.SrcSize != info.Size() || !e.row().SummaryStale {
		t.Errorf("after a change: %+v, %+v", got, e.row())
	}
}

func TestLearningsHaveNoSuggestion(t *testing.T) {
	e := newEnv(t)
	e.suggests(`{"title":"Beans"}`)
	made := e.create(KindLearnings)
	if made.Suggest != nil || !strings.HasSuffix(made.Content, `SUGGEST: {"title":"Beans"}`) {
		t.Errorf("made = %+v", made)
	}
	sent := e.claude.calls()[0].Stdin
	if !strings.Contains(sent, defaultLearnings) || strings.Contains(sent, "SUGGEST:") || strings.Contains(sent, "Known projects") {
		t.Errorf("prompt = %s", sent)
	}

	e.create(KindSummary)
	kinds := []string{}
	for _, in := range e.get() {
		kinds = append(kinds, in.Kind)
	}
	if !slices.Equal(kinds, []string{"learnings", "summary"}) {
		t.Errorf("kinds = %v", kinds)
	}
}

func TestConfiguredPrompts(t *testing.T) {
	e := newEnv(t)
	e.prompts = config.Prompts{Summary: "MY SUMMARY", Suggest: "MY SUGGEST"}
	e.create(KindSummary)
	if sent := e.claude.calls()[0].Stdin; !strings.Contains(sent, "MY SUMMARY\n\nMY SUGGEST\nKnown projects: ") {
		t.Errorf("prompt = %s", sent)
	}
}

func TestCreateChecksInOrder(t *testing.T) {
	e := newEnv(t)
	for _, c := range []struct{ file, kind, want string }{
		{"../x", "other", "unknown kind"},
		{"../x.jsonl", KindSummary, "bad file"},
		{"p/notes.txt", KindSummary, "not a session file"},
		{"p/missing.jsonl", KindSummary, "not found"},
	} {
		if _, err := e.Create(ctx, c.file, c.kind); err == nil || err.Error() != c.want {
			t.Errorf("%s %s: %v, want %s", c.file, c.kind, err, c.want)
		}
	}
	write(t, filepath.Join(e.dirs.Sessions, "p", "blank.jsonl"), `{"type":"mode"}`)
	if _, err := e.Create(ctx, "p/blank.jsonl", KindSummary); !errors.Is(err, ErrNoContent) {
		t.Errorf("empty session: %v", err)
	}
	if n := len(e.claude.calls()); n != 0 {
		t.Errorf("%d prompts were sent", n)
	}

	for name, call := range map[string]func(string) error{
		"Get":     func(f string) error { _, err := e.Get(ctx, f); return err },
		"Delete":  func(f string) error { return e.Delete(ctx, f, KindSummary) },
		"Apply":   func(f string) error { _, err := e.ApplySuggestion(ctx, ApplyRequest{File: f}); return err },
		"Dismiss": func(f string) error { _, err := e.DismissSuggestion(ctx, f); return err },
	} {
		if err := call("../x.jsonl"); !errors.Is(err, sessions.ErrBadFile) {
			t.Errorf("%s: %v", name, err)
		}
		if err := call("p/missing.jsonl"); !errors.Is(err, sessions.ErrNotFound) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestFailuresStoreNothing(t *testing.T) {
	e := newEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "refuse")
	if _, err := e.Create(ctx, file, KindSummary); err == nil || err.Error() != "Claude Code CLI failed: Not logged in" {
		t.Errorf("refused: %v", err)
	}
	t.Setenv("FAKE_CLAUDE_MODE", "")
	t.Setenv("FAKE_CLAUDE_ANSWER", `SUGGEST: {"title":"a"}`)
	if _, err := e.Create(ctx, file, KindSummary); !errors.Is(err, ErrEmptyAnswer) {
		t.Errorf("only a suggestion: %v", err)
	}
	if got := e.get(); len(got) != 0 {
		t.Errorf("stored = %+v", got)
	}
	// The lock was released both times.
	t.Setenv("FAKE_CLAUDE_ANSWER", "")
	e.create(KindSummary)
}

func TestOneGenerationPerSessionAndKind(t *testing.T) {
	e := newEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "hold")
	done := make(chan error, 3)
	start := func(file, kind string) {
		go func() {
			_, err := e.Create(ctx, file, kind)
			done <- err
		}()
	}
	start(file, KindSummary)
	e.claude.wait("call", 1)
	if _, err := e.Create(ctx, file, KindSummary); err == nil || err.Error() != "already generating" {
		t.Errorf("the same again: %v", err)
	}
	// Another kind and another session run beside it.
	start(file, KindLearnings)
	start("p/"+other+".jsonl", KindSummary)
	e.claude.wait("call", 3)
	write(t, filepath.Join(e.claude.record, "release"))
	for range 3 {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
	e.create(KindSummary)
}

func TestCancelStoresNothing(t *testing.T) {
	e := newEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	cancelled, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := e.Create(cancelled, file, KindSummary)
		done <- err
	}()
	e.claude.wait("pid", 1)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
	if got := e.get(); len(got) != 0 {
		t.Errorf("stored = %+v", got)
	}
}

func TestCloseStopsWhatRuns(t *testing.T) {
	e := newEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	done := make(chan error, 1)
	go func() {
		_, err := e.Create(ctx, file, KindSummary)
		done <- err
	}()
	e.claude.wait("pid", 1)
	started := time.Now()
	e.Close()
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("closing took %v", took)
	}
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the call did not return")
	}
	if _, err := e.Create(ctx, file, KindLearnings); err == nil {
		t.Error("a closed service started a run")
	}
	if got := e.get(); len(got) != 0 {
		t.Errorf("stored = %+v", got)
	}
}

func TestDelete(t *testing.T) {
	e := newEnv(t)
	e.create(KindSummary)
	e.create(KindLearnings)
	for _, kind := range []string{KindSummary, KindSummary, "other"} {
		if err := e.Delete(ctx, file, kind); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.get(); len(got) != 1 || got[0].Kind != KindLearnings {
		t.Errorf("left = %+v", got)
	}
}

// recorded is what applying a suggestion can change.
func (e env) recorded() string {
	row := e.row()
	state := ""
	for _, in := range e.get() {
		state += in.SuggestState
	}
	list, err := e.names.List(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	data, _ := json.Marshal([]any{row.Name, row.Project, row.Tags, state, list})
	return string(data)
}

func TestApplySuggestion(t *testing.T) {
	e := newEnv(t)
	if _, err := e.names.SetSessionTags(ctx, id, []string{"old"}); err != nil {
		t.Fatal(err)
	}
	untouched := e.recorded()
	all := ApplyRequest{File: file, Title: "Beans", Project: "Allotment", Tags: []string{"Soil"}}

	// Without a saved suggestion nothing is applied, with or without a summary.
	for range 2 {
		if _, err := e.ApplySuggestion(ctx, all); err == nil || err.Error() != "no suggestion to update" {
			t.Errorf("apply: %v", err)
		}
		if _, err := e.DismissSuggestion(ctx, file); !errors.Is(err, ErrNoSuggestion) {
			t.Errorf("dismiss: %v", err)
		}
		if got := e.recorded(); got != untouched {
			t.Errorf("changed to %s", got)
		}
		e.create(KindSummary) // an answer without a suggestion
	}

	e.suggests(`{"title":"Beans","project":"Allotment","tags":["soil"]}`)
	e.create(KindSummary)
	pending := e.recorded()

	// Whatever part fails, none is kept.
	var tags []string
	for i := range 30 {
		tags = append(tags, "t"+strings.Repeat("x", i))
	}
	for want, req := range map[string]ApplyRequest{
		"name too long":         {File: file, Title: strings.Repeat("n", 201), Project: "Allotment"},
		"name must be one line": {File: file, Title: "a\nb"},
		"project name too long": {File: file, Title: "Beans", Project: strings.Repeat("p", 81)},
		"at most 30 tags":       {File: file, Title: "Beans", Project: "Allotment", Tags: tags},
	} {
		if _, err := e.ApplySuggestion(ctx, req); err == nil || err.Error() != want {
			t.Errorf("error = %v, want %s", err, want)
		}
		if got := e.recorded(); got != pending {
			t.Errorf("%s: changed to %s", want, got)
		}
	}

	got, err := e.ApplySuggestion(ctx, all)
	if err != nil || got.State != "applied" {
		t.Fatalf("apply = %+v, %v", got, err)
	}
	row := e.row()
	if row.Name != "Beans" || row.Project != "Allotment" || !slices.Equal(row.Tags, []string{"old", "soil"}) || row.SuggestionPending {
		t.Errorf("row = %+v", row)
	}
	in := e.get()[0]
	if in.SuggestState != "applied" || in.Suggest == nil || in.Suggest.ProjectKnown == nil || !*in.Suggest.ProjectKnown {
		t.Errorf("insight = %+v", in)
	}

	// Empty parts are left alone.
	if _, err := e.ApplySuggestion(ctx, ApplyRequest{File: file, Title: "  ", Project: " ", Tags: []string{}}); err != nil {
		t.Fatal(err)
	}
	if row := e.row(); row.Name != "Beans" || row.Project != "Allotment" || len(row.Tags) != 2 {
		t.Errorf("row = %+v", row)
	}

	// Regenerating makes the suggestion pending again.
	if again := e.create(KindSummary); again.SuggestState != "" || e.get()[0].SuggestState != "" || !e.row().SuggestionPending {
		t.Errorf("after regenerating: %+v", e.get())
	}
	state, err := e.DismissSuggestion(ctx, file)
	if err != nil || state.State != "dismissed" {
		t.Fatalf("dismiss = %+v, %v", state, err)
	}
	if got := e.get()[0]; got.SuggestState != "dismissed" || e.row().SuggestionPending {
		t.Errorf("insight = %+v", got)
	}
}

func TestProjectOfAWorkingDirectoryIsKnown(t *testing.T) {
	e := newEnv(t)
	e.suggests(`{"project":"SHED"}`)
	made := e.create(KindSummary)
	if known := made.Suggest.ProjectKnown; known == nil || !*known {
		t.Errorf("suggest = %+v", made.Suggest)
	}
}
