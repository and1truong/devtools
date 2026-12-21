package appcore

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"devtools/core/projects"
	"devtools/core/sessions"
	"devtools/core/store"
	"devtools/core/testenv"
)

func TestProjectsAndTagsServices(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	holder := &Holder{}
	service, tags := NewProjects(holder), NewTags(holder)

	for name, call := range map[string]func() error{
		"Projects.List":     func() error { _, err := service.List(ctx, SourceClaude); return err },
		"SetSessionProject": func() error { return service.SetSessionProject(ctx, SourceClaude, "one", "p") },
		"Projects.Rename":   func() error { _, err := service.Rename(ctx, SourceClaude, "a", "b"); return err },
		"Merge":             func() error { _, err := service.Merge(ctx, SourceClaude, "a", "b"); return err },
		"Delete":            func() error { return service.Delete(ctx, SourceClaude, "a") },
		"SetSessionTags":    func() error { _, err := tags.SetSessionTags(ctx, SourceClaude, "one", nil); return err },
		"Tags.List":         func() error { _, err := tags.List(ctx, SourceClaude); return err },
		"Tags.Rename":       func() error { _, err := tags.Rename(ctx, SourceClaude, "a", "b"); return err },
	} {
		if err := call(); err == nil || err.Error() != "starting" {
			t.Fatalf("%s before publishing: %v", name, err)
		}
	}

	if err := os.MkdirAll(d.Sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","uuid":"u1","cwd":"/w/garden","message":{"content":"hello"}}` + "\n"
	if err := os.WriteFile(filepath.Join(d.Sessions, "one.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list := sessions.New(d.Sessions, db.DB(), sessions.NewDirMover(d.Trash))
	holder.Publish(&Deps{Store: db, Sources: map[string]*Source{SourceClaude: {Name: SourceClaude, Store: db, Sessions: list, Projects: projects.New(db.DB(), list.ProjectRefs)}}})

	if got, err := service.Rename(ctx, SourceClaude, "garden", "Plot"); err != nil || got.Name != "Plot" {
		t.Fatalf("rename = %+v, %v", got, err)
	}
	if err := service.SetSessionProject(ctx, SourceClaude, "one", "Shed"); err != nil {
		t.Fatal(err)
	}
	if got, err := service.Merge(ctx, SourceClaude, "Shed", "plot"); err != nil || got.Name != "Plot" {
		t.Fatalf("merge = %+v, %v", got, err)
	}
	if got, err := service.List(ctx, SourceClaude); err != nil || len(got) != 1 || got[0].Name != "Plot" || got[0].Count != 1 {
		t.Errorf("projects = %+v, %v", got, err)
	}
	if err := service.Delete(ctx, SourceClaude, "Plot"); err != nil {
		t.Fatal(err)
	}

	if got, err := tags.SetSessionTags(ctx, SourceClaude, "one", []string{"B", "a"}); err != nil || !slices.Equal(got.Tags, []string{"a", "b"}) {
		t.Fatalf("set tags = %+v, %v", got, err)
	}
	if got, err := tags.Rename(ctx, SourceClaude, "a", "c"); err != nil || got.Name != "c" {
		t.Fatalf("rename tag = %+v, %v", got, err)
	}
	if got, err := tags.List(ctx, SourceClaude); err != nil || !slices.Equal(got, []projects.TagCount{{Name: "b", Count: 1}, {Name: "c", Count: 1}}) {
		t.Errorf("tags = %+v, %v", got, err)
	}
	rows, err := list.List(ctx)
	if err != nil || len(rows.Sessions) != 1 || rows.Sessions[0].Project != "garden" ||
		!slices.Equal(rows.Sessions[0].Tags, []string{"b", "c"}) {
		t.Errorf("rows = %+v, %v", rows, err)
	}
}
