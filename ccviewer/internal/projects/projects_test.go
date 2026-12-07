package projects

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"

	"ccviewer/internal/store"
	"ccviewer/internal/testenv"
)

var ctx = context.Background()

// env is a service over a temporary database, with the sessions of refs.
type env struct {
	*Service
	t    *testing.T
	refs []SessionRef
}

func newEnv(t *testing.T, refs ...SessionRef) *env {
	t.Helper()
	dirs := testenv.Isolate(t)
	db, err := store.Open(ctx, dirs.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	e := &env{t: t, refs: refs}
	e.Service = New(db.DB(), func(context.Context) ([]SessionRef, error) { return e.refs, nil })
	return e
}

// project is the effective project of a session of refs; "~" marks a derived
// one.
func (e *env) project(id string) string {
	e.t.Helper()
	r, err := Load(ctx, e.db, id)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, ref := range e.refs {
		if ref.ID == id {
			name, derived := r.Effective(ref.ID, ref.Cwd)
			if derived {
				return "~" + name
			}
			return name
		}
	}
	e.t.Fatalf("no session %q", id)
	return ""
}

func (e *env) wantProjects(want map[string]string) {
	e.t.Helper()
	for id, name := range want {
		if got := e.project(id); got != name {
			e.t.Errorf("project of %s = %q, want %q", id, got, name)
		}
	}
}

// wantList compares List, ids aside, with want.
func (e *env) wantList(want ...Project) {
	e.t.Helper()
	list, err := e.List(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	for i := range list {
		if list[i].Registered != (list[i].ID > 0) {
			e.t.Errorf("id of %+v", list[i])
		}
		list[i].ID = 0
	}
	if !reflect.DeepEqual(list, want) {
		e.t.Errorf("list = %+v, want %+v", list, want)
	}
}

func (e *env) set(id, name string) {
	e.t.Helper()
	if err := e.SetSessionProject(ctx, id, name); err != nil {
		e.t.Fatalf("assigning %s to %q: %v", id, name, err)
	}
}

func (e *env) rename(name, newName, want string) {
	e.t.Helper()
	if got, err := e.Rename(ctx, name, newName); err != nil || got.Name != want {
		e.t.Fatalf("renaming %q to %q = %+v, %v", name, newName, got, err)
	}
}

func (e *env) merge(from, into, want string) {
	e.t.Helper()
	if got, err := e.Merge(ctx, from, into); err != nil || got.Name != want {
		e.t.Fatalf("merging %q into %q = %+v, %v", from, into, got, err)
	}
}

func (e *env) count(table string) (n int) {
	e.t.Helper()
	if err := e.db.QueryRow("SELECT count(*) FROM " + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// wantRows checks how many projects and aliases are recorded.
func (e *env) wantRows(projects, aliases int) {
	e.t.Helper()
	if p, a := e.count("projects"), e.count("project_aliases"); p != projects || a != aliases {
		e.t.Errorf("%d projects and %d aliases, want %d and %d", p, a, projects, aliases)
	}
}

func TestDerive(t *testing.T) {
	for cwd, want := range map[string]string{
		"":                                      "",
		"/":                                     "",
		"/Users/demo/work/garden":               "garden",
		"/Users/demo/work/garden/":              "garden",
		"/Users/demo/work/garden/beds":          "beds",
		"/w/garden/.claude/worktrees/fix":       "garden",
		"/w/garden/.claude/worktrees/fix/a/b":   "garden",
		"/w/garden/.worktrees/fix":              "garden",
		"/w/garden/.worktrees/fix/sub":          "garden",
		"/w/g/.worktrees/a/.claude/worktrees/b": "g",
		// Without a worktree below them these are ordinary directories.
		"/w/garden/.worktrees":        ".worktrees",
		"/w/garden/.claude/worktrees": "worktrees",
		"/w/garden/.claude":           ".claude",
		"/w/garden/.claude/skills":    "skills",
		"/.worktrees/x":               "",
	} {
		if got := Derive(cwd); got != want {
			t.Errorf("Derive(%q) = %q, want %q", cwd, got, want)
		}
	}
}

func TestCleanName(t *testing.T) {
	for _, c := range []struct {
		in, out string
		err     error
	}{
		{" Garden shed ", "Garden shed", nil},
		{strings.Repeat("é", 80), strings.Repeat("é", 80), nil},
		{strings.Repeat("é", 81), "", ErrNameLong},
		{"  ", "", ErrNameEmpty},
		{"a\nb", "", ErrNameInvalid},
		{"a b", "", ErrNameInvalid},
		{"a\tb", "", ErrNameInvalid},
		{"a\x00b", "", ErrNameInvalid},
	} {
		if out, err := CleanName(c.in); out != c.out || !errors.Is(err, c.err) {
			t.Errorf("CleanName(%q) = %q, %v", c.in, out, err)
		}
	}
}

var gardens = []SessionRef{
	{ID: "a", Cwd: "/w/garden"},
	{ID: "b", Cwd: "/w/garden/.worktrees/x"},
	{ID: "c", Cwd: "/w/shed"},
	{ID: "d"},
}

func TestSetSessionProject(t *testing.T) {
	e := newEnv(t, gardens...)
	e.wantProjects(map[string]string{"a": "~garden", "b": "~garden", "c": "~shed", "d": ""})
	e.wantList(Project{Name: "garden", Count: 2}, Project{Name: "shed", Count: 1})

	// A new name is registered; the sessions of that directory follow it.
	e.set("d", " Shed ")
	e.wantProjects(map[string]string{"c": "Shed", "d": "Shed"})
	// A name in another case is the same project.
	e.set("a", "SHED")
	e.wantProjects(map[string]string{"a": "Shed", "b": "~garden"})
	e.wantList(Project{Name: "Shed", Count: 3, Registered: true}, Project{Name: "garden", Count: 1})

	e.set("a", "")
	e.set("d", "")
	e.wantProjects(map[string]string{"a": "~garden", "d": ""})
	// A registered project without sessions stays listed.
	e.set("c", "Other")
	e.wantList(Project{Name: "garden", Count: 2}, Project{Name: "Other", Count: 1, Registered: true},
		Project{Name: "Shed", Registered: true})
	// Returning a session without records to automatic records nothing.
	rows := e.count("session_meta")
	e.set("unknown", "")
	if n := e.count("session_meta"); n != rows {
		t.Errorf("session_meta rows = %d, want %d", n, rows)
	}

	for _, c := range []struct {
		id, name string
		err      error
	}{
		{"../x", "p", ErrBadID},
		{"", "", ErrBadID},
		{"a", "  ", ErrNameEmpty},
		{"a", "two\nlines", ErrNameInvalid},
		{"a", strings.Repeat("n", 81), ErrNameLong},
	} {
		if err := e.SetSessionProject(ctx, c.id, c.name); !errors.Is(err, c.err) {
			t.Errorf("SetSessionProject(%q, %q) = %v, want %v", c.id, c.name, err, c.err)
		}
	}
}

func TestAssignmentKeepsTheName(t *testing.T) {
	e := newEnv(t, gardens...)
	if _, err := e.db.Exec("INSERT INTO session_meta (id, name) VALUES ('a', 'Mine')"); err != nil {
		t.Fatal(err)
	}
	e.set("a", "p")
	e.set("a", "")
	var name string
	if err := e.db.QueryRow("SELECT name FROM session_meta WHERE id = 'a'").Scan(&name); err != nil || name != "Mine" {
		t.Errorf("name = %q, %v", name, err)
	}
}

func TestRename(t *testing.T) {
	e := newEnv(t, gardens...)
	// A derived project is registered by renaming it; its directories follow.
	e.rename("garden", " Allotment ", "Allotment")
	e.wantRows(1, 1)
	e.set("c", "garden") // by hand, through the alias
	e.wantProjects(map[string]string{"a": "Allotment", "b": "Allotment", "c": "Allotment"})
	e.wantList(Project{Name: "Allotment", Count: 3, Registered: true})

	id := func() (id int64) {
		if err := e.db.QueryRow("SELECT id FROM projects").Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	before := id()
	// The id and the assignments stay; former names are aliases.
	e.rename("allotment", "Plot", "Plot")
	e.wantProjects(map[string]string{"a": "Plot", "c": "Plot"})
	e.wantRows(1, 2)
	if id() != before {
		t.Errorf("id %d, was %d", id(), before)
	}
	// An alias names the project too, also to give it that name back.
	e.rename("garden", "Allotment", "Allotment")
	e.wantProjects(map[string]string{"a": "Allotment"})
	e.set("d", "plot")
	e.wantProjects(map[string]string{"d": "Allotment"})
	// Only the case changes: no alias is needed.
	e.rename("Allotment", "ALLOTMENT", "ALLOTMENT")
	e.rename("ALLOTMENT", "ALLOTMENT", "ALLOTMENT")
	e.wantRows(1, 2)
}

func TestRenameUnchangedOrCase(t *testing.T) {
	e := newEnv(t, gardens...)
	// Nothing happens, nothing is registered.
	e.rename("shed", " shed ", "shed")
	e.wantRows(0, 0)
	e.rename("shed", "Shed", "Shed")
	e.wantProjects(map[string]string{"c": "Shed"})
	e.wantRows(1, 0)
}

func TestRenameRefused(t *testing.T) {
	e := newEnv(t, gardens...)
	e.set("d", "Shop")
	e.rename("Shop", "Store", "Store") // "Shop" is now an alias
	e.set("d", "Barn")
	for _, c := range []struct {
		name, newName string
		err           error
	}{
		{"Barn", "store", ErrExists}, // a registered project
		{"Barn", "shop", ErrExists},  // an alias of one
		{"Barn", "SHED", ErrExists},  // a derived one
		{"garden", "Store", ErrExists},
		{"garden", "shed", ErrExists},
		{"", "x", ErrNameEmpty},
		{"Barn", " ", ErrNameEmpty},
		{"Barn", "a\rb", ErrNameInvalid},
		{"Barn", strings.Repeat("n", 81), ErrNameLong},
	} {
		if got, err := e.Rename(ctx, c.name, c.newName); !errors.Is(err, c.err) {
			t.Errorf("Rename(%q, %q) = %+v, %v, want %v", c.name, c.newName, got, err, c.err)
		}
	}
	if err := ErrExists.Error(); err != "project already exists — use Merge" {
		t.Error(err)
	}
	e.wantRows(2, 1)
	// A directory name no session shows any more is free.
	e.set("c", "Barn")
	e.rename("Barn", "shed", "shed")
}

func TestMerge(t *testing.T) {
	e := newEnv(t, gardens...)
	e.set("d", "Old")
	e.rename("Old", "Bits", "Bits")
	e.set("c", "Sheds")
	e.merge("bits", "sheds", "Sheds")
	e.wantProjects(map[string]string{"c": "Sheds", "d": "Sheds"})
	e.wantRows(1, 2)
	// The former name and its alias now lead to the target.
	for _, name := range []string{"old", "BITS"} {
		e.set("a", name)
		e.wantProjects(map[string]string{"a": "Sheds"})
	}
	e.set("a", "")
	// A derived project becomes an alias of the target.
	e.merge("garden", "Sheds", "Sheds")
	e.wantProjects(map[string]string{"a": "Sheds", "b": "Sheds"})
	e.wantList(Project{Name: "Sheds", Count: 4, Registered: true})
	// Merging a project into itself, by any of its names, changes nothing.
	for _, from := range []string{"Sheds", "old", "garden"} {
		e.merge(from, "SHEDS", "Sheds")
	}
	e.wantRows(1, 3)
}

func TestMergeIntoDerived(t *testing.T) {
	e := newEnv(t, gardens...)
	e.merge("shed", "SHED", "SHED")
	e.wantRows(0, 0)
	e.set("d", "Barn")
	e.merge("Barn", "garden", "garden")
	e.wantProjects(map[string]string{"a": "garden", "d": "garden"})
	// Both derived.
	e.merge("shed", "yard", "yard")
	e.wantProjects(map[string]string{"c": "yard"})
	for _, c := range []struct {
		from, into string
		err        error
	}{
		{"", "x", ErrNameEmpty},
		{"x", " ", ErrNameEmpty},
		{"garden", strings.Repeat("n", 81), ErrNameLong},
	} {
		if _, err := e.Merge(ctx, c.from, c.into); !errors.Is(err, c.err) {
			t.Errorf("Merge(%q, %q) = %v, want %v", c.from, c.into, err, c.err)
		}
	}
}

func TestDelete(t *testing.T) {
	e := newEnv(t, gardens...)
	e.rename("garden", "Plot", "Plot")
	e.set("c", "Plot")
	e.tag("c", "kept")
	// Only the name of a registered project deletes it, not an alias.
	for _, name := range []string{"garden", "shed", ""} {
		if err := e.Delete(ctx, name); !errors.Is(err, ErrNotFound) {
			t.Errorf("Delete(%q) = %v", name, err)
		}
	}
	if err := e.Delete(ctx, "plot"); err != nil {
		t.Fatal(err)
	}
	e.wantProjects(map[string]string{"a": "~garden", "c": "~shed"})
	e.wantRows(0, 0)
	if n := e.count("session_tags"); n != 1 {
		t.Errorf("%d tags", n)
	}
}

func TestKnown(t *testing.T) {
	e := newEnv(t, gardens...)
	e.set("a", "Barn")
	e.rename("Barn", "Shop", "Shop")
	for name, want := range map[string]bool{
		"shop": true, "BARN": true, // registered, and its alias
		"Garden": true, "shed": true, // derived, even from a session assigned elsewhere
		"yard": false, "": false, " ": false,
	} {
		if got, err := e.Known(ctx, name); err != nil || got != want {
			t.Errorf("Known(%q) = %v, %v", name, got, err)
		}
	}
}

func TestSessionsFailure(t *testing.T) {
	e := newEnv(t)
	failure := errors.New("no list")
	e.sessions = func(context.Context) ([]SessionRef, error) { return nil, failure }
	_, listErr := e.List(ctx)
	_, renameErr := e.Rename(ctx, "a", "b")
	_, knownErr := e.Known(ctx, "a")
	for _, err := range []error{listErr, renameErr, knownErr} {
		if !errors.Is(err, failure) {
			t.Errorf("error = %v", err)
		}
	}
}

func TestPartsOfATransaction(t *testing.T) {
	e := newEnv(t, gardens...)
	failure := errors.New("later step")
	err := e.inTx(ctx, func(tx *sql.Tx) error {
		if err := AssignProject(ctx, tx, "a", "New"); err != nil {
			t.Fatal(err)
		}
		if err := MergeTags(ctx, tx, "a", []string{"x"}); err != nil {
			t.Fatal(err)
		}
		return failure
	})
	if !errors.Is(err, failure) {
		t.Error(err)
	}
	e.wantRows(0, 0)
	if n := e.count("session_tags"); n != 0 {
		t.Errorf("%d tags", n)
	}
}
