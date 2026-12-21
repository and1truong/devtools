package sessions

import (
	"os"
	"path/filepath"
	"testing"

	"devtools/core/devin"
	"devtools/core/devin/devintest"
	"devtools/core/store"
	"devtools/core/testenv"
)

func devinEnv(t *testing.T) (env, *devintest.DB, *devin.DB) {
	t.Helper()
	dirs := testenv.Isolate(t)
	fixture := devintest.New(t)
	app, err := store.Open(ctx, dirs.DevinViewerDB)
	if err != nil {
		t.Fatal(err)
	}
	cli := devin.Open(fixture.Path())
	t.Cleanup(func() {
		cli.Close()
		app.Close()
	})
	e := env{Service: NewDevin(cli, app.DB()), dirs: dirs, t: t}
	return e, fixture, cli
}

func TestDevinListDetailAndEntries(t *testing.T) {
	e, fixture, _ := devinEnv(t)
	fixture.One("little-word", "A Devin session", "/work/koel", 1000, 2000)
	fixture.AddSession(devintest.Session{ID: "hidden-one", Title: "Gone", Cwd: "/work/x", Model: "swe-2-high", Created: 1000, LastActive: 3000, Hidden: 1})

	list, err := e.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list.Sessions) != 1 || list.Sessions[0].ID != "little-word" || list.Sessions[0].Title != "A Devin session" {
		t.Fatalf("list = %+v", list.Sessions)
	}
	row := list.Sessions[0]
	if row.File != "little-word" || row.Cwd != "/work/koel" || row.Msgs != 2 || row.Project != "koel" {
		t.Errorf("row = %+v", row)
	}
	d, err := e.Detail(ctx, "little-word")
	if err != nil {
		t.Fatal(err)
	}
	if d.ID != "little-word" || d.EntryCount != 4 || len(d.UserMessages) != 1 || d.Stats.ToolCalls != 1 {
		t.Errorf("detail = %+v", d)
	}
	entries, err := e.Entries(ctx, "little-word", 0, 0)
	if err != nil || len(entries.Entries) != 4 {
		t.Fatalf("entries = %+v, %v", entries, err)
	}
	if got := entries.Entries[1].Message; got == nil || got.Role != "user" || got.Blocks[0].Text != "list the files" {
		t.Errorf("user entry = %+v", got)
	}
	call, err := e.ToolCall(ctx, "little-word", "call-1")
	if err != nil || call.Name != "exec" || call.Result == nil || call.Result.Text != "README.md" {
		t.Errorf("tool call = %+v, %v", call, err)
	}
	msg, err := e.Message(ctx, "little-word", "m-a1")
	if err != nil || !msg.Found || msg.Entry == nil || msg.Entry.Message == nil {
		t.Errorf("message = %+v, %v", msg, err)
	}
	// A key that is not a Devin session is not found; a hidden one neither.
	for _, file := range []string{"nope", "hidden-one", "a.jsonl"} {
		if _, err := e.Detail(ctx, file); err == nil {
			t.Errorf("%q: no error", file)
		}
	}
}

func TestDevinRenameAndTrash(t *testing.T) {
	e, fixture, _ := devinEnv(t)
	fixture.One("little-word", "", "/work/koel", 1000, 2000)

	if err := e.Rename(ctx, "little-word", "My name"); err != nil {
		t.Fatal(err)
	}
	list, err := e.List(ctx)
	if err != nil || len(list.Sessions) != 1 || list.Sessions[0].Name != "My name" {
		t.Fatalf("list after rename = %+v, %v", list, err)
	}
	// Trash hides the session in the Devin database; nothing is deleted.
	if err := e.Trash(ctx, "little-word"); err != nil {
		t.Fatal(err)
	}
	if fixture.Hidden("little-word") != 1 {
		t.Error("the Devin session is not hidden")
	}
	list, err = e.List(ctx)
	if err != nil || len(list.Sessions) != 0 {
		t.Errorf("list after trash = %+v, %v", list, err)
	}
	if _, err := e.Detail(ctx, "little-word"); err != ErrNotFound {
		t.Errorf("detail after trash = %v", err)
	}
	if err := e.Trash(ctx, "little-word"); err != ErrNotFound {
		t.Errorf("second trash = %v", err)
	}
	if _, err := os.Stat(fixture.Path()); err != nil {
		t.Errorf("the Devin database is gone: %v", err)
	}
}

func TestDevinListReportsADamagedDatabase(t *testing.T) {
	dirs := testenv.Isolate(t)
	path := filepath.Join(t.TempDir(), "sessions.db")
	if err := os.WriteFile(path, []byte("not a database"), 0o600); err != nil {
		t.Fatal(err)
	}
	app, err := store.Open(ctx, dirs.DevinViewerDB)
	if err != nil {
		t.Fatal(err)
	}
	defer app.Close()
	cli := devin.Open(path)
	defer cli.Close()
	service := NewDevin(cli, app.DB())
	if _, err := service.List(ctx); err == nil {
		t.Error("a damaged Devin database gave an empty list and no error")
	}
}
