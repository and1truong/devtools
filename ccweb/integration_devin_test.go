package main

import (
	"testing"

	"devtools/core/devin/devintest"
)

// The Devin source over the real wiring: its list, detail, rename and trash,
// in its own database, without touching the sessions of Claude Code.
func TestDevinSource(t *testing.T) {
	fixture := devintest.New(t)
	fixture.One("little-word", "A Devin session", "/work/koel", 1000, 2000)
	a := startApp(t, map[string]string{"CC_DEVIN_DB": fixture.Path()}, nil)

	res := a.ok("Sessions.List", "devin")
	rows := list(t, res["sessions"])
	if len(rows) != 1 || rows[0].(map[string]any)["file"] != "little-word" {
		t.Fatalf("Devin list = %v", rows)
	}
	d := a.ok("Sessions.Detail", "devin", "little-word")
	if d["id"] != "little-word" || d["title"] != "A Devin session" {
		t.Errorf("detail = %v", d)
	}
	if code, v := a.call("Sessions.Rename", "devin", "little-word", "My name"); code != 200 || v != nil {
		t.Fatalf("Rename: %d %v", code, v)
	}
	if got := a.ok("Sessions.Detail", "devin", "little-word")["name"]; got != "My name" {
		t.Errorf("name = %v", got)
	}
	if code, v := a.call("Sessions.Trash", "devin", "little-word"); code != 200 || v != nil {
		t.Fatalf("Trash: %d %v", code, v)
	}
	if fixture.Hidden("little-word") != 1 {
		t.Error("the Devin session is not hidden")
	}
	if rows := list(t, a.ok("Sessions.List", "devin")["sessions"]); len(rows) != 0 {
		t.Errorf("Devin list after trash = %v", rows)
	}
	// Claude Code still lists its own three sessions.
	if rows := list(t, a.ok("Sessions.List", "claude")["sessions"]); len(rows) != 3 {
		t.Errorf("Claude list = %d rows", len(rows))
	}
	info := a.ok("AppInfo.Get")
	sources, _ := info["sources"].([]any)
	if len(sources) != 2 {
		t.Errorf("sources = %v", info["sources"])
	}
}
