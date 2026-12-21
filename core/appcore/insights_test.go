package appcore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"devtools/core/insights"
	"devtools/core/projects"
	"devtools/core/sessions"
	"devtools/core/store"
	"devtools/core/testenv"
)

func TestInsightsService(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	holder := &Holder{}
	service := NewInsights(holder)

	for name, call := range map[string]func() error{
		"Get":    func() error { _, err := service.Get(ctx, SourceClaude, "one.jsonl"); return err },
		"Create": func() error { _, err := service.Create(ctx, SourceClaude, "one.jsonl", "summary"); return err },
		"Delete": func() error { return service.Delete(ctx, SourceClaude, "one.jsonl", "summary") },
		"ApplySuggestion": func() error {
			_, err := service.ApplySuggestion(ctx, SourceClaude, insights.ApplyRequest{File: "one.jsonl"})
			return err
		},
		"DismissSuggestion": func() error { _, err := service.DismissSuggestion(ctx, SourceClaude, "one.jsonl"); return err },
		"Running":           func() error { _, err := service.Running(ctx, SourceClaude, "one"); return err },
		"RunningAll":        func() error { _, err := service.RunningAll(ctx, SourceClaude); return err },
		"Cancel":            func() error { return service.Cancel(ctx, SourceClaude, "one", "summary") },
		"Status":            func() error { _, err := service.Status(ctx, false); return err },
	} {
		if err := call(); err == nil || err.Error() != "starting" {
			t.Fatalf("%s before publishing: %v", name, err)
		}
	}

	if err := os.MkdirAll(d.Sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","uuid":"u1","message":{"content":"hello"}}` + "\n"
	if err := os.WriteFile(filepath.Join(d.Sessions, "one.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list := sessions.New(d.Sessions, db.DB(), sessions.NewDirMover(d.Trash))
	names := projects.New(db.DB(), list.ProjectRefs)
	// A claude that is not there: no real one may run from a test.
	var states []string
	runs := insights.New(db.DB(), list, names, insights.Options{ClaudePath: filepath.Join(d.Root, "no-claude"), Model: "haiku",
		Progress: func(p insights.InsightProgress) { states = append(states, p.State) }})
	defer runs.Close()
	t.Setenv("SHELL", filepath.Join(d.Root, "no-shell"))
	holder.Publish(&Deps{Store: db, Sources: map[string]*Source{SourceClaude: {Name: SourceClaude, Store: db, Sessions: list, Projects: names, Insights: runs}}})

	if got, err := service.Get(ctx, SourceClaude, "one.jsonl"); err != nil || len(got.Insights) != 0 || len(got.Kinds) != 2 {
		t.Errorf("get = %+v, %v", got, err)
	}
	if _, err := service.Create(ctx, SourceClaude, "one.jsonl", "summary"); !errors.Is(err, insights.ErrNoClaude) {
		t.Errorf("create without claude: %v", err)
	}
	if !slices.Equal(states, []string{"running", "failed"}) {
		t.Errorf("states = %v", states)
	}
	if got, err := service.Running(ctx, SourceClaude, "one"); err != nil || len(got) != 0 {
		t.Errorf("running = %v, %v", got, err)
	}
	if got, err := service.RunningAll(ctx, SourceClaude); err != nil || got == nil || len(got) != 0 {
		t.Errorf("running all = %#v, %v", got, err)
	}
	if err := service.Cancel(ctx, SourceClaude, "one", "summary"); err != nil {
		t.Error(err)
	}
	if got, err := service.Status(ctx, false); err != nil || got.ClaudeAvailable || got.Problem != insights.ErrNoClaude.Error() {
		t.Errorf("status = %+v, %v", got, err)
	}
	if err := service.Delete(ctx, SourceClaude, "one.jsonl", "summary"); err != nil {
		t.Error(err)
	}
	if _, err := service.ApplySuggestion(ctx, SourceClaude, insights.ApplyRequest{File: "one.jsonl", Title: "x"}); !errors.Is(err, insights.ErrNoSuggestion) {
		t.Errorf("apply: %v", err)
	}
	if _, err := service.DismissSuggestion(ctx, SourceClaude, "one.jsonl"); !errors.Is(err, insights.ErrNoSuggestion) {
		t.Errorf("dismiss: %v", err)
	}
}
