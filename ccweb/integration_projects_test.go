package main

// W5: the projects and tags services over the real wiring, as W4's tests do
// for sessions: every method through POST /rpc, the error texts as core gives
// them (spec 04), the effect on Sessions.List, and Unicode through JSON.

import (
	"context"
	"slices"
	"strings"
	"testing"

	"devtools/core/projects"
	"devtools/core/testenv"
)

// projectRows returns the projects as {name: count}, and the raw objects.
func projectRows(t *testing.T, a *app) (map[string]int, []map[string]any) {
	t.Helper()
	code, v := a.call("Projects.List", "claude")
	if code != 200 {
		t.Fatalf("Projects.List: %d %v", code, v)
	}
	counts := map[string]int{}
	var rows []map[string]any
	for _, r := range list(t, v) {
		row := r.(map[string]any)
		counts[row["name"].(string)] = int(row["count"].(float64))
		rows = append(rows, row)
	}
	return counts, rows
}

// tagCounts returns Tags.List as {tag: count}.
func tagCounts(t *testing.T, a *app) map[string]int {
	t.Helper()
	code, v := a.call("Tags.List", "claude")
	if code != 200 {
		t.Fatalf("Tags.List: %d %v", code, v)
	}
	counts := map[string]int{}
	for _, r := range list(t, v) {
		row := r.(map[string]any)
		counts[row["name"].(string)] = int(row["count"].(float64))
	}
	return counts
}

func tagsOf(t *testing.T, a *app, file string) []string {
	t.Helper()
	return anyStrings(rowOf(t, a, file)["tags"])
}

func TestProjectsListAndAssignment(t *testing.T) {
	a := startApp(t, nil, nil)

	counts, rows := projectRows(t, a)
	if counts["garden"] < 1 {
		t.Fatalf("projects = %v, want garden from the working directories", counts)
	}
	for _, r := range rows {
		// A project that only comes from working directories is not registered
		// and has no id (0: json v2's omitempty keeps a zero number, as MyGo's).
		if r["registered"] != false || r["id"] != float64(0) {
			t.Errorf("%v is registered before anything was set", r)
		}
	}
	before := counts["garden"]
	row := rowOf(t, a, sessionThree)
	if row["project"] != "garden" {
		t.Fatalf("session three is in %v, the fixture changed", row["project"])
	}

	// Assign: a new name is registered and the session moves to it.
	if code, v := a.call("Projects.SetSessionProject", "claude", idThree, "Shed"); code != 200 || v != nil {
		t.Fatalf("SetSessionProject: %d %v", code, v)
	}
	if got := rowOf(t, a, sessionThree); got["project"] != "Shed" || got["projectDerived"] != false {
		t.Errorf("row after assigning = project %v derived %v", got["project"], got["projectDerived"])
	}
	counts, rows = projectRows(t, a)
	if counts["Shed"] != 1 || counts["garden"] != before-1 {
		t.Errorf("projects after assigning = %v (garden was %d)", counts, before)
	}
	registered := false
	for _, r := range rows {
		if r["name"] == "Shed" {
			registered = r["registered"] == true && r["id"] != nil
		}
	}
	if !registered {
		t.Errorf("Shed is not listed as registered with an id: %v", rows)
	}
	if a.ok("Sessions.Detail", "claude", sessionThree)["projectManual"] != true {
		t.Errorf("detail does not say the project was set by hand")
	}

	// "" returns the session to its working directory's project.
	if code, v := a.call("Projects.SetSessionProject", "claude", idThree, ""); code != 200 || v != nil {
		t.Fatalf("clearing: %d %v", code, v)
	}
	if got := rowOf(t, a, sessionThree)["project"]; got != "garden" {
		t.Errorf("project after clearing = %v", got)
	}
}

func TestProjectsRenameMergeDelete(t *testing.T) {
	a := startApp(t, nil, nil)

	// Rename: the result is the new name; the old name stays an alias.
	res := a.ok("Projects.Rename", "claude", "garden", "Plot")
	if res["name"] != "Plot" {
		t.Fatalf("Rename = %v", res)
	}
	counts, _ := projectRows(t, a)
	if counts["Plot"] < 1 || counts["garden"] != 0 {
		t.Errorf("projects after rename = %v", counts)
	}
	if got := rowOf(t, a, sessionThree)["project"]; got != "Plot" {
		t.Errorf("row project after rename = %v", got)
	}
	plot := counts["Plot"]

	// Merge: everything of one project goes into the other, whose name is returned.
	a.ok("Projects.SetSessionProject", "claude", idThree, "Shed")
	res = a.ok("Projects.Merge", "claude", "Shed", "plot")
	if res["name"] != "Plot" {
		t.Fatalf("Merge = %v (the target's own spelling is returned)", res)
	}
	counts, _ = projectRows(t, a)
	if _, has := counts["Shed"]; has || counts["Plot"] != plot {
		t.Errorf("projects after merge = %v, want Plot=%d and no Shed", counts, plot)
	}
	if got := rowOf(t, a, sessionThree)["project"]; got != "Plot" {
		t.Errorf("row project after merge = %v", got)
	}

	// Delete: the sessions go back to automatic.
	if code, v := a.call("Projects.Delete", "claude", "Plot"); code != 200 || v != nil {
		t.Fatalf("Delete: %d %v", code, v)
	}
	counts, _ = projectRows(t, a)
	if _, has := counts["Plot"]; has {
		t.Errorf("Plot is still listed after delete: %v", counts)
	}
	if counts["garden"] < 1 {
		t.Errorf("garden did not come back from the working directories: %v", counts)
	}
	if got := rowOf(t, a, sessionThree)["project"]; got != "garden" {
		t.Errorf("row project after delete = %v", got)
	}
}

// The texts are those of spec 04 and core/projects; the screens show them as they are.
func TestProjectsErrorTexts(t *testing.T) {
	a := startApp(t, nil, nil)
	a.ok("Projects.SetSessionProject", "claude", idThree, "Shed")
	long := strings.Repeat("x", 81)

	for _, c := range []struct {
		method string
		args   []any
		want   error
	}{
		{"Projects.SetSessionProject", []any{"claude", "../not an id", "p"}, projects.ErrBadID},
		{"Projects.SetSessionProject", []any{"claude", idThree, "   "}, projects.ErrNameEmpty},
		{"Projects.SetSessionProject", []any{"claude", idThree, long}, projects.ErrNameLong},
		{"Projects.SetSessionProject", []any{"claude", idThree, "two\nlines"}, projects.ErrNameInvalid},
		{"Projects.Rename", []any{"claude", "", "x"}, projects.ErrNameEmpty},
		{"Projects.Rename", []any{"claude", "Shed", ""}, projects.ErrNameEmpty},
		{"Projects.Rename", []any{"claude", "Shed", long}, projects.ErrNameLong},
		{"Projects.Rename", []any{"claude", "Shed", "a\tb"}, projects.ErrNameInvalid},
		{"Projects.Rename", []any{"claude", "Shed", "garden"}, projects.ErrExists},
		{"Projects.Merge", []any{"claude", "", "Shed"}, projects.ErrNameEmpty},
		{"Projects.Merge", []any{"claude", "Shed", " "}, projects.ErrNameEmpty},
		{"Projects.Delete", []any{"claude", "nothing"}, projects.ErrNotFound},
		// garden only comes from working directories: nothing registered to delete.
		{"Projects.Delete", []any{"claude", "garden"}, projects.ErrNotFound},
	} {
		if got := a.fails(c.method, c.args...); got != c.want.Error() {
			t.Errorf("%s(%v) = %q, want %q", c.method, c.args, got, c.want)
		}
	}
	// Spelled out once, so that a change of core's wording is seen here too.
	for want, err := range map[string]error{
		"bad id":                             projects.ErrBadID,
		"project name is empty":              projects.ErrNameEmpty,
		"project name too long":              projects.ErrNameLong,
		"invalid project name":               projects.ErrNameInvalid,
		"project already exists — use Merge": projects.ErrExists,
		"project not found":                  projects.ErrNotFound,
	} {
		if err.Error() != want {
			t.Errorf("core says %q, spec 04 says %q", err, want)
		}
	}
	// A failed call changed nothing.
	if got := rowOf(t, a, sessionThree)["project"]; got != "Shed" {
		t.Errorf("project after refused calls = %v", got)
	}
}

func TestTagsSetListAndRename(t *testing.T) {
	a := startApp(t, nil, nil)
	if got := tagCounts(t, a); len(got) != 0 {
		t.Fatalf("tags before = %v", got)
	}

	// Normalized: lower case, dashes for whitespace, no empty or repeated, sorted.
	res := a.ok("Tags.SetSessionTags", "claude", idOne, []string{"Bug Fix", "bug-fix", " wip ", ""})
	if got := anyStrings(res["tags"]); !slices.Equal(got, []string{"bug-fix", "wip"}) {
		t.Fatalf("SetSessionTags = %v", res)
	}
	if got := tagsOf(t, a, sessionOne); !slices.Equal(got, []string{"bug-fix", "wip"}) {
		t.Errorf("row tags = %v", got)
	}
	a.ok("Tags.SetSessionTags", "claude", "22222222-2222-4222-8222-222222222222", []string{"wip"})
	if got := tagCounts(t, a); got["wip"] != 2 || got["bug-fix"] != 1 || len(got) != 2 {
		t.Errorf("Tags.List = %v", got)
	}
	// The most used first.
	_, v := a.call("Tags.List", "claude")
	if first := list(t, v)[0].(map[string]any); first["name"] != "wip" {
		t.Errorf("first tag = %v", first)
	}

	// Rename into an existing tag merges the two.
	res = a.ok("Tags.Rename", "claude", "bug-fix", "WIP")
	if res["name"] != "wip" {
		t.Fatalf("Rename = %v", res)
	}
	if got := tagCounts(t, a); got["wip"] != 2 || len(got) != 1 {
		t.Errorf("Tags.List after merge = %v", got)
	}
	if got := tagsOf(t, a, sessionOne); !slices.Equal(got, []string{"wip"}) {
		t.Errorf("row tags after merge = %v", got)
	}
	// Renaming in place; the same name after normalization does nothing and answers it.
	if res = a.ok("Tags.Rename", "claude", "wip", "Done Soon"); res["name"] != "done-soon" {
		t.Fatalf("Rename in place = %v", res)
	}
	if res = a.ok("Tags.Rename", "claude", "done-soon", "DONE SOON"); res["name"] != "done-soon" {
		t.Fatalf("Rename to itself = %v", res)
	}
	if got := tagCounts(t, a); got["done-soon"] != 2 || len(got) != 1 {
		t.Errorf("Tags.List after renames = %v", got)
	}

	// Clearing the tags of a session.
	res = a.ok("Tags.SetSessionTags", "claude", idOne, []string{})
	if tags, ok := res["tags"].([]any); !ok || len(tags) != 0 {
		t.Errorf("clearing = %v, want {\"tags\":[]}", res)
	}
	if got := tagCounts(t, a); got["done-soon"] != 1 {
		t.Errorf("Tags.List after clearing = %v", got)
	}
}

func TestTagsErrorTexts(t *testing.T) {
	a := startApp(t, nil, nil)
	a.ok("Tags.SetSessionTags", "claude", idOne, []string{"keep"})

	var many []string
	for i := range 31 {
		many = append(many, "tag"+strings.Repeat("x", i))
	}
	long := strings.Repeat("y", 41)

	for _, c := range []struct {
		method string
		args   []any
		want   string
	}{
		{"Tags.SetSessionTags", []any{"claude", "../not an id", []string{"a"}}, projects.ErrBadID.Error()},
		{"Tags.SetSessionTags", []any{"claude", idOne, many}, "at most 30 tags"},
		{"Tags.SetSessionTags", []any{"claude", idOne, []string{long}}, `tag "` + long + `" longer than 40 chars`},
		{"Tags.Rename", []any{"claude", "nothing", "x"}, "tag not found"},
		{"Tags.Rename", []any{"claude", "", "x"}, "tag not found"},
		{"Tags.Rename", []any{"claude", "keep", ""}, "tag name is empty"},
		{"Tags.Rename", []any{"claude", "keep", "  "}, "tag name is empty"},
		{"Tags.Rename", []any{"claude", "keep", long}, `tag "` + long + `" longer than 40 chars`},
	} {
		if got := a.fails(c.method, c.args...); got != c.want {
			t.Errorf("%s = %q, want %q", c.method, got, c.want)
		}
	}
	// Texts of spec 04 section 2.
	for want, err := range map[string]error{
		"at most 30 tags":   projects.ErrTooManyTags,
		"tag not found":     projects.ErrTagNotFound,
		"tag name is empty": projects.ErrTagEmpty,
	} {
		if err.Error() != want {
			t.Errorf("core says %q, spec 04 says %q", err, want)
		}
	}
	// A refused call changed nothing.
	if got := tagsOf(t, a, sessionOne); !slices.Equal(got, []string{"keep"}) {
		t.Errorf("tags after refused calls = %v", got)
	}
}

// Tag text is Unicode: JSON carries it as UTF-8, and the stored form is NFC, so a
// tag typed with a combining accent is the one typed with the composed letter.
func TestTagsUnicodeThroughJSON(t *testing.T) {
	a := startApp(t, nil, nil)
	const composed, decomposed = "café-crème", "Café Crème"

	res := a.ok("Tags.SetSessionTags", "claude", idOne, []string{decomposed, "Ünï Çode", "日本語 タグ"})
	want := []string{composed, "ünï-çode", "日本語-タグ"}
	slices.Sort(want)
	if got := anyStrings(res["tags"]); !slices.Equal(got, want) {
		t.Fatalf("tags = %q, want %q", got, want)
	}
	// The same tag typed the other way is one tag, on the second session too.
	a.ok("Tags.SetSessionTags", "claude", "22222222-2222-4222-8222-222222222222", []string{composed})
	if got := tagCounts(t, a); got[composed] != 2 || len(got) != 3 {
		t.Errorf("Tags.List = %v", got)
	}
	// Renaming by the decomposed spelling finds the tag, and the result is NFC.
	if res = a.ok("Tags.Rename", "claude", decomposed, "Crème Brûlée"); res["name"] != "crème-brûlée" {
		t.Fatalf("Rename = %v", res)
	}
	if got := tagCounts(t, a); got["crème-brûlée"] != 2 || got[composed] != 0 {
		t.Errorf("Tags.List after rename = %v", got)
	}
	// A project name keeps its text, with its case, through the round trip.
	if res = a.ok("Projects.Rename", "claude", "garden", "Vườn Rau 🌱"); res["name"] != "Vườn Rau 🌱" {
		t.Fatalf("Projects.Rename = %v", res)
	}
	if got := rowOf(t, a, sessionThree)["project"]; got != "Vườn Rau 🌱" {
		t.Errorf("row project = %q", got)
	}
}

// The screens map over these: [] and not null when there is nothing.
func TestProjectsAndTagsEmptyResultsAreNotNull(t *testing.T) {
	dirs := testenv.Isolate(t)
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h, dirs)
	base, client := signIn(t, r.launchURL(t))
	a := &app{t: t, dirs: dirs, base: base, client: client, run: r}

	for _, method := range []string{"Projects.List", "Tags.List"} {
		code, raw := a.callRaw(context.Background(), method, "claude")
		if code != 200 || raw != "[]" {
			t.Errorf("%s with no sessions: %d %s, want []", method, code, raw)
		}
	}
	// A tag list for a session that has no transcript is stored all the same
	// (the id need not exist) but is not listed: only listed sessions count.
	code, raw := a.callRaw(context.Background(), "Tags.SetSessionTags", "claude", idOne, []string{})
	if code != 200 || raw != `{"tags":[]}` {
		t.Errorf("SetSessionTags with none: %d %s, want {\"tags\":[]}", code, raw)
	}
	code, raw = a.callRaw(context.Background(), "Tags.SetSessionTags", "claude", idOne, nil)
	if code != 200 || raw != `{"tags":[]}` {
		t.Errorf("SetSessionTags with null: %d %s, want {\"tags\":[]}", code, raw)
	}
}
