package app

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"ccviewer/internal/sessions"
	"ccviewer/internal/store"
	"ccviewer/internal/testenv"
)

func TestSessionsService(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	holder := &Holder{}
	service := NewSessions(holder)

	for name, call := range map[string]func() error{
		"List":   func() error { _, err := service.List(ctx); return err },
		"Rename": func() error { return service.Rename(ctx, "one", "x") },
		"Trash":  func() error { return service.Trash(ctx, "one.jsonl") },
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
	trash := SessionTrash(d.Trash)
	if _, ok := trash.(*sessions.DirMover); !ok {
		t.Fatalf("with a trash directory: %T", trash)
	}
	holder.Publish(&Deps{Store: db, Sessions: sessions.New(d.Sessions, db.DB(), trash)})

	if err := service.Rename(ctx, "one", "Greeting"); err != nil {
		t.Fatal(err)
	}
	list, err := service.List(ctx)
	if err != nil || len(list.Sessions) != 1 || list.Sessions[0].Name != "Greeting" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if detail, err := service.Detail(ctx, "one.jsonl"); err != nil || detail.EntryCount != 1 {
		t.Errorf("detail = %+v, %v", detail, err)
	}
	if page, err := service.Entries(ctx, "one.jsonl", 0, 0); err != nil || len(page.Entries) != 1 {
		t.Errorf("entries = %+v, %v", page, err)
	}
	if page, err := service.Message(ctx, "one.jsonl", "u1"); err != nil || !page.Found {
		t.Errorf("message = %+v, %v", page, err)
	}
	if block, err := service.Block(ctx, "one.jsonl", "", 0, 0); err != nil || block.Text != "hello" {
		t.Errorf("block = %+v, %v", block, err)
	}
	if blocks, err := service.MessageText(ctx, "one.jsonl", "u1"); err != nil || len(blocks) != 1 || blocks[0].Text != "hello" {
		t.Errorf("message text = %+v, %v", blocks, err)
	}
	for name, call := range map[string]func() error{
		"ToolInput":   func() error { _, err := service.ToolInput(ctx, "one.jsonl", "none"); return err },
		"MessageText": func() error { _, err := service.MessageText(ctx, "one.jsonl", "none"); return err },
		"Subagent":    func() error { _, err := service.Subagent(ctx, "one.jsonl", "none", 0, 0); return err },
		"ToolCall":    func() error { _, err := service.ToolCall(ctx, "one.jsonl", "none"); return err },
		"Block":       func() error { _, err := service.Block(ctx, "one.jsonl", "", 0, 9); return err },
	} {
		if err := call(); err == nil || err.Error() != "not found" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := service.Trash(ctx, "one.jsonl"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(d.Trash, "one.jsonl")); err != nil {
		t.Error(err)
	}
}

// Without a configured directory, files go to the system's trash. The mover is
// only looked at here, never called.
func TestSystemTrashByDefault(t *testing.T) {
	if _, ok := SessionTrash("").(sessions.MoverFunc); !ok {
		t.Errorf("mover = %T", SessionTrash(""))
	}
}
