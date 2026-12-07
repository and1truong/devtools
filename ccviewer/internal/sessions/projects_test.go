package sessions

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"ccviewer/internal/projects"
	"ccviewer/internal/transcript"
)

func TestListShowsTheEffectiveProject(t *testing.T) {
	e := fixtureEnv(t)
	service := projects.New(e.db, e.ProjectRefs)
	type shown struct {
		project        string
		derived, known bool
	}
	// The list and the detail show the same project.
	want := func(file string, w shown) {
		t.Helper()
		detail, err := e.Detail(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range []Row{e.row(file), detail.Row} {
			if got := (shown{r.Project, r.ProjectDerived, r.ProjectKnown}); got != w {
				t.Errorf("%s: %+v, want %+v", file, got, w)
			}
		}
	}
	e.write("tree/worktree.jsonl", `{"type":"user","uuid":"u","cwd":"/w/orchard/.claude/worktrees/x","message":{"content":"hi"}}`)
	e.write("tree/nowhere.jsonl", prompt("hi"))
	want(garden, shown{"beds", true, true})
	want("tree/worktree.jsonl", shown{"orchard", true, true})
	want("tree/nowhere.jsonl", shown{})

	if err := service.SetSessionProject(ctx, "nowhere", "Herbs"); err != nil {
		t.Fatal(err)
	}
	want("tree/nowhere.jsonl", shown{"Herbs", false, true})
	// Through an alias.
	if _, err := service.Rename(ctx, "beds", "Raised beds"); err != nil {
		t.Fatal(err)
	}
	want(garden, shown{"Raised beds", false, true})

	list, err := service.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, p := range list {
		counts[p.Name] = p.Count
	}
	rows := map[string]int{}
	for _, r := range e.list() {
		if r.Project != "" {
			rows[r.Project]++
		}
	}
	if !maps.Equal(counts, rows) {
		t.Errorf("project counts %v, rows %v", counts, rows)
	}

	if err := service.Delete(ctx, "Raised beds"); err != nil {
		t.Fatal(err)
	}
	want(garden, shown{"beds", true, true})
}

func TestDetailSaysWhereTheProjectComesFrom(t *testing.T) {
	e := newEnv(t)
	service := projects.New(e.db, e.ProjectRefs)
	e.write("a/one.jsonl", `{"type":"user","uuid":"u","cwd":"/w/orchard/.worktrees/x","message":{"content":"hi"}}`)
	e.write("a/nowhere.jsonl", prompt("hi"))
	type shown struct {
		project, derived string
		manual, known    bool
	}
	want := func(file string, w shown) {
		t.Helper()
		d, err := e.Detail(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		if got := (shown{d.Project, d.DerivedProject, d.ProjectManual, d.ProjectKnown}); got != w {
			t.Errorf("%s: %+v, want %+v", file, got, w)
		}
		data, err := json.Marshal(d)
		if err != nil || !strings.Contains(string(data), `"projectManual":`) || !strings.Contains(string(data), `"derivedProject":`) {
			t.Errorf("%s, %v", data, err)
		}
	}
	assign := func(id, name string) {
		t.Helper()
		if err := service.SetSessionProject(ctx, id, name); err != nil {
			t.Fatal(err)
		}
	}

	// Automatic.
	want("a/one.jsonl", shown{"orchard", "orchard", false, true})
	// Automatic through an alias: the derived name stays that of the directory.
	if _, err := service.Rename(ctx, "orchard", "Fruit"); err != nil {
		t.Fatal(err)
	}
	want("a/one.jsonl", shown{"Fruit", "orchard", false, true})
	// Manual, also when it is what automatic would give.
	assign("one", "Herbs")
	want("a/one.jsonl", shown{"Herbs", "orchard", true, true})
	assign("one", "Fruit")
	want("a/one.jsonl", shown{"Fruit", "orchard", true, true})
	assign("one", "")
	want("a/one.jsonl", shown{"Fruit", "orchard", false, true})

	// No working directory.
	want("a/nowhere.jsonl", shown{})
	assign("nowhere", "Herbs")
	want("a/nowhere.jsonl", shown{"Herbs", "", true, true})
}

// A session the app made for an insight is not listed, so it makes no project.
func TestProjectRefsFollowTheList(t *testing.T) {
	e := newEnv(t)
	e.write("a/one.jsonl", `{"type":"user","uuid":"u","cwd":"/w/real","message":{"content":"hi"}}`)
	e.write("a/two.jsonl", `{"type":"user","uuid":"u","cwd":"/w/insight","message":{"content":"`+transcript.InsightMarker+` x"}}`)
	refs, err := e.ProjectRefs(ctx)
	if err != nil || !slices.Equal(refs, []projects.SessionRef{{ID: "one", Cwd: "/w/real"}}) {
		t.Errorf("refs = %+v, %v", refs, err)
	}
}
