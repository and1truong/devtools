package appcore

import (
	"context"
	"testing"

	"devtools/core/devin/devintest"
	"devtools/core/store"
	"devtools/core/testenv"
)

// The Devin source has its own database, apart from the one of Claude Code,
// and the two lists never see each other's sessions.
func TestPrepareDevinSource(t *testing.T) {
	ctx := context.Background()
	d := testenv.Isolate(t)
	fixture := devintest.New(t)
	fixture.One("little-word", "A Devin session", "/work/koel", 1000, 2000)
	deps := mustPrepare(t, dataDirEnv(t, d, d.Data, map[string]string{"CC_DEVIN_DB": fixture.Path()}))

	if deps.Config.DevinViewerDB == deps.Config.DBPath {
		t.Fatalf("the Devin source shares the database of Claude Code: %s", deps.Config.DBPath)
	}
	holder := &Holder{}
	holder.Publish(deps)
	sessions := NewSessions(holder)

	devin, err := sessions.List(ctx, SourceDevin)
	if err != nil || len(devin.Sessions) != 1 || devin.Sessions[0].ID != "little-word" {
		t.Fatalf("Devin list = %+v, %v", devin, err)
	}
	claude, err := sessions.List(ctx, SourceClaude)
	if err != nil || len(claude.Sessions) != 0 {
		t.Fatalf("Claude list = %+v, %v", claude, err)
	}
	if _, err := sessions.List(ctx, "other"); err == nil {
		t.Error("an unknown source was accepted")
	}
	insightsService := NewInsights(holder)
	if got, err := insightsService.Get(ctx, SourceDevin, "little-word"); err != nil || len(got.Insights) != 0 || len(got.Kinds) != 2 {
		t.Errorf("Devin insights = %+v, %v", got, err)
	}
	if projectsService := NewProjects(holder); projectsService == nil {
		t.Fatal("no projects service")
	} else if list, err := projectsService.List(ctx, SourceDevin); err != nil || len(list) != 1 || list[0].Name != "koel" {
		t.Errorf("Devin projects = %+v, %v", list, err)
	}

	if err := sessions.Rename(ctx, SourceDevin, "little-word", "My name"); err != nil {
		t.Fatal(err)
	}
	devin, err = sessions.List(ctx, SourceDevin)
	if err != nil || devin.Sessions[0].Name != "My name" {
		t.Fatalf("Devin list after rename = %+v, %v", devin, err)
	}
	count := func(path, table string) int {
		t.Helper()
		db, err := store.Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		var n int
		if err := db.DB().QueryRow("SELECT count(*) FROM " + table + " WHERE id = 'little-word'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count(deps.Config.DBPath, "session_meta"); n != 0 {
		t.Errorf("the name of the Devin session is in the Claude database (%d rows)", n)
	}
	if n := count(deps.Config.DevinViewerDB, "session_meta"); n != 1 {
		t.Errorf("the name of the Devin session is not in the Devin database (%d rows)", n)
	}

	if err := sessions.Trash(ctx, SourceDevin, "little-word"); err != nil {
		t.Fatal(err)
	}
	if fixture.Hidden("little-word") != 1 {
		t.Error("the Devin session is not hidden in the Devin database")
	}
	if devin, err := sessions.List(ctx, SourceDevin); err != nil || len(devin.Sessions) != 0 {
		t.Errorf("Devin list after trash = %+v, %v", devin, err)
	}
}

func TestSourcesInfo(t *testing.T) {
	got := SourcesInfo()
	if len(got) != 2 || got[0].ID != SourceClaude || got[0].Label != "Claude Code" || got[1].ID != SourceDevin || got[1].Label != "Devin" {
		t.Errorf("SourcesInfo = %+v", got)
	}
}
