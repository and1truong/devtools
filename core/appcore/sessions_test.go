package appcore

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"devtools/core/sessions"
	"devtools/core/store"
	"devtools/core/testenv"
)

func TestSessionsService(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	holder := &Holder{}
	service := NewSessions(holder)

	for name, call := range map[string]func() error{
		"List":   func() error { _, err := service.List(ctx, SourceClaude); return err },
		"Rename": func() error { return service.Rename(ctx, SourceClaude, "one", "x") },
		"Trash":  func() error { return service.Trash(ctx, SourceClaude, "one.jsonl") },
	} {
		if err := call(); err == nil || err.Error() != "starting" {
			t.Fatalf("%s before publishing: %v", name, err)
		}
	}

	file := filepath.Join(d.Sessions, "one.jsonl")
	if err := os.MkdirAll(d.Sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	line := `{"type":"user","uuid":"u1","message":{"content":"hello"}}` + "\n"
	if err := os.WriteFile(file, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// The configured directory takes what is trashed: nothing in a test may
	// reach the system's trash.
	claudeSessions := sessions.New(d.Sessions, db.DB(), sessions.NewDirMover(d.Trash))
	holder.Publish(&Deps{Store: db, Sources: map[string]*Source{SourceClaude: {Name: SourceClaude, Store: db, Sessions: claudeSessions}}})

	if err := service.Rename(ctx, SourceClaude, "one", "Greeting"); err != nil {
		t.Fatal(err)
	}
	list, err := service.List(ctx, SourceClaude)
	if err != nil || len(list.Sessions) != 1 || list.Sessions[0].Name != "Greeting" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if detail, err := service.Detail(ctx, SourceClaude, "one.jsonl"); err != nil || detail.EntryCount != 1 {
		t.Errorf("detail = %+v, %v", detail, err)
	}
	if page, err := service.Entries(ctx, SourceClaude, "one.jsonl", 0, 0); err != nil || len(page.Entries) != 1 {
		t.Errorf("entries = %+v, %v", page, err)
	}
	if page, err := service.Message(ctx, SourceClaude, "one.jsonl", "u1"); err != nil || !page.Found {
		t.Errorf("message = %+v, %v", page, err)
	}
	if block, err := service.Block(ctx, SourceClaude, "one.jsonl", "", 0, 0); err != nil || block.Text != "hello" {
		t.Errorf("block = %+v, %v", block, err)
	}
	if block, err := service.MessageText(ctx, SourceClaude, "one.jsonl", "u1", 0); err != nil || block.Text != "hello" {
		t.Errorf("message text = %+v, %v", block, err)
	}
	for name, call := range map[string]func() error{
		"ToolInput":   func() error { _, err := service.ToolInput(ctx, SourceClaude, "one.jsonl", "none"); return err },
		"MessageText": func() error { _, err := service.MessageText(ctx, SourceClaude, "one.jsonl", "none", 0); return err },
		"Subagent":    func() error { _, err := service.Subagent(ctx, SourceClaude, "one.jsonl", "none", 0, 0); return err },
		"ToolCall":    func() error { _, err := service.ToolCall(ctx, SourceClaude, "one.jsonl", "none"); return err },
		"Block":       func() error { _, err := service.Block(ctx, SourceClaude, "one.jsonl", "", 0, 9); return err },
	} {
		if err := call(); err == nil || err.Error() != "not found" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := service.Trash(ctx, SourceClaude, "one.jsonl"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d.Trash, "one.jsonl")); err != nil {
		t.Error(err)
	}
}
