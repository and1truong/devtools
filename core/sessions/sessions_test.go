package sessions

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"devtools/core/store"
	"devtools/core/testenv"
	"devtools/core/transcript"
)

const (
	project  = "-Users-demo-work-garden"
	gardenID = "11111111-1111-4111-8111-111111111111"
	seedsID  = "22222222-2222-4222-8222-222222222222"
	queuedID = "33333333-3333-4333-8333-333333333333"
	garden   = project + "/" + gardenID + ".jsonl"
	seeds    = project + "/" + seedsID + ".jsonl"
	queued   = project + "/" + queuedID + ".jsonl"
)

var ctx = context.Background()

// env is a service over temporary directories. It moves trashed files into a
// temporary directory, never to the system's trash.
type env struct {
	*Service
	dirs testenv.Dirs
	t    *testing.T
}

// newEnv returns a service whose sessions root does not exist.
func newEnv(t *testing.T) env {
	t.Helper()
	dirs := testenv.Isolate(t)
	db, err := store.Open(ctx, dirs.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return env{Service: New(dirs.Sessions, db.DB(), NewDirMover(dirs.Trash)), dirs: dirs, t: t}
}

// fixtureEnv returns a service over a copy of the synthetic sessions.
func fixtureEnv(t *testing.T) env {
	t.Helper()
	e := newEnv(t)
	if err := os.CopyFS(e.dirs.Sessions, os.DirFS(filepath.Join("..", "testdata", "sessions"))); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e env) path(file string) string {
	return filepath.Join(e.dirs.Sessions, filepath.FromSlash(file))
}

func (e env) write(file string, lines ...string) {
	e.t.Helper()
	writeFile(e.t, e.path(file), lines...)
}

func writeFile(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func (e env) exec(query string, args ...any) {
	e.t.Helper()
	if _, err := e.db.Exec(query, args...); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
}

func (e env) count(query string) (n int) {
	e.t.Helper()
	if err := e.db.QueryRow(query).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", query, err)
	}
	return n
}

func (e env) list() []Row {
	e.t.Helper()
	got, err := e.List(ctx)
	if err != nil {
		e.t.Fatal(err)
	}
	return got.Sessions
}

func (e env) row(file string) Row {
	e.t.Helper()
	for _, r := range e.list() {
		if r.File == file {
			return r
		}
	}
	e.t.Fatalf("%s is not listed", file)
	return Row{}
}

func files(rows []Row) []string {
	var names []string
	for _, r := range rows {
		names = append(names, r.File)
	}
	return names
}

func near(a, b float64) bool { return a-b < 1e-9 && b-a < 1e-9 }

func prompt(text string) string {
	return `{"type":"user","uuid":"u","timestamp":"2026-01-01T00:00:00Z","message":{"content":"` + text + `"}}`
}

func TestList(t *testing.T) {
	e := fixtureEnv(t)
	got, err := e.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The newest activity first.
	if want := []string{queued, seeds, garden}; !slices.Equal(files(got.Sessions), want) {
		t.Fatalf("files = %v, want %v", files(got.Sessions), want)
	}
	if now := time.Now().UnixMilli(); got.Now > now || got.Now < now-60000 {
		t.Errorf("now = %d", got.Now)
	}
	r := got.Sessions[2]
	if r.ID != gardenID || r.Title != "Herb watering" || r.Name != "" || r.Cwd != "/Users/demo/work/garden/beds" ||
		r.Model != "claude-opus-5-5" || r.Msgs != 9 || r.Subagents != 3 || r.UnknownPrice {
		t.Errorf("row = %+v", r)
	}
	if !near(r.Cost, 1.302) || !near(r.CostSub, 0.702) {
		t.Errorf("cost = %v, sub %v", r.Cost, r.CostSub)
	}
	info, err := os.Stat(e.path(garden))
	if err != nil {
		t.Fatal(err)
	}
	if r.Size != info.Size() || r.FileMod != info.ModTime().UnixMilli() ||
		r.Started != time.Date(2026, 3, 2, 10, 0, 0, 0, time.UTC).UnixMilli() ||
		r.LastActive != time.Date(2026, 3, 2, 10, 22, 5, 0, time.UTC).UnixMilli() {
		t.Errorf("file state and times = %+v", r)
	}
	if r.Tags == nil || r.HasSummary || r.SummaryStale || r.SuggestionPending || r.TLDR != "" {
		t.Errorf("a session without records = %+v", r)
	}
}

func TestListJoinsWhatIsRecorded(t *testing.T) {
	e := fixtureEnv(t)
	before := e.row(garden)
	if err := e.Rename(ctx, gardenID, "My herbs"); err != nil {
		t.Fatal(err)
	}
	e.exec("INSERT INTO session_tags (session_id, tag) VALUES (?, 'water'), (?, 'herbs'), (?, 'other')", gardenID, gardenID, seedsID)
	insight := `INSERT INTO insights (session_id, kind, content, model, src_size, src_mod, created_at, suggest_json, suggest_state)
		VALUES (?, ?, ?, 'haiku', ?, ?, 0, ?, ?)`
	e.exec(insight, gardenID, "summary", "\n TL;DR:  Watering set up. \nmore", before.Size, before.FileMod, `{"title":"x"}`, "pending")
	e.exec(insight, seedsID, "summary", "No first line.", 1, 1, `{"title":"x"}`, "dismissed")
	e.exec(insight, queuedID, "learnings", "TL;DR: not the summary", 1, 1, nil, "pending")

	r := e.row(garden)
	if r.Name != "My herbs" || !slices.Equal(r.Tags, []string{"herbs", "water"}) || !r.HasSummary ||
		r.TLDR != "Watering set up." || r.SummaryStale || !r.SuggestionPending {
		t.Errorf("garden = %+v", r)
	}
	if r := e.row(seeds); !r.HasSummary || r.TLDR != "" || !r.SummaryStale || r.SuggestionPending || !slices.Equal(r.Tags, []string{"other"}) {
		t.Errorf("seeds = %+v", r)
	}
	if r := e.row(queued); r.HasSummary || r.TLDR != "" {
		t.Errorf("queued = %+v", r)
	}

	// Another size or modification time makes the summary stale.
	later := time.UnixMilli(before.FileMod).Add(time.Second)
	if err := os.Chtimes(e.path(garden), later, later); err != nil {
		t.Fatal(err)
	}
	if r := e.row(garden); !r.SummaryStale {
		t.Errorf("a touched session = %+v", r)
	}
}

func TestListWithoutARoot(t *testing.T) {
	e := newEnv(t)
	empty := func(what string) {
		t.Helper()
		got, err := e.List(ctx)
		if err != nil || got.Sessions == nil || len(got.Sessions) != 0 {
			t.Errorf("%s: %+v, %v", what, got.Sessions, err)
		}
	}
	empty("missing")
	if _, err := os.Lstat(e.dirs.Sessions); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the root was created: %v", err)
	}
	writeFile(t, e.dirs.Sessions, "a file, not a directory")
	empty("a file")
	if err := os.Remove(e.dirs.Sessions); err != nil {
		t.Fatal(err)
	}
	e.write("p/one.jsonl", prompt("hi"))
	if err := os.Chmod(e.dirs.Sessions, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(e.dirs.Sessions, 0o700) })
	if _, err := os.ReadDir(e.dirs.Sessions); err != nil { // not as root
		empty("unreadable")
	}
}

func TestScanFindsSessionsOnly(t *testing.T) {
	e := newEnv(t)
	for _, file := range []string{
		"top.jsonl", "p/one.jsonl", "p/deeper/two.jsonl",
		// None of these is a session.
		"p/a.b.jsonl", "p/notes.txt", "p/one/subagents/agent-x.jsonl", "p/one/tool-results/r.jsonl",
		"p/subagents/y.jsonl", "p/" + strings.Repeat("a", 101) + ".jsonl",
	} {
		e.write(file, prompt("hi"))
	}
	e.write("p/mine.jsonl", prompt(transcript.InsightMarker+`\nSummarize this.`))
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "far.jsonl"), prompt("hi"))
	for link, target := range map[string]string{
		"p/linked.jsonl": filepath.Join(outside, "far.jsonl"),
		"linkdir":        outside,
	} {
		if err := os.Symlink(target, e.path(link)); err != nil {
			t.Fatal(err)
		}
	}
	got := files(e.list())
	slices.Sort(got)
	if want := []string{"p/deeper/two.jsonl", "p/one.jsonl", "top.jsonl"}; !slices.Equal(got, want) {
		t.Errorf("files = %v, want %v", got, want)
	}
}

// The root itself may be a link, as a ~/.claude kept elsewhere is.
func TestLinkedRoot(t *testing.T) {
	e := newEnv(t)
	real := filepath.Join(t.TempDir(), "real")
	writeFile(t, filepath.Join(real, "p", "one.jsonl"), prompt("hi"))
	if err := os.Symlink(real, e.dirs.Sessions); err != nil {
		t.Fatal(err)
	}
	if got := files(e.list()); !slices.Equal(got, []string{"p/one.jsonl"}) {
		t.Fatalf("files = %v", got)
	}
	if _, err := e.Detail(ctx, "p/one.jsonl"); err != nil {
		t.Error(err)
	}
}

func TestSummaryCache(t *testing.T) {
	e := fixtureEnv(t)
	e.list()
	if n := e.count("SELECT count(*) FROM summary_cache"); n != 3 {
		t.Fatalf("cache rows = %d", n)
	}
	// A title that only the cache has tells whether the file was parsed.
	mark := func() {
		t.Helper()
		e.exec("UPDATE summary_cache SET json = json_set(json, '$.title', 'cached')")
	}
	expect := func(what string, reparsed ...string) {
		t.Helper()
		for _, r := range e.list() {
			if got, want := r.Title != "cached", slices.Contains(reparsed, r.File); got != want {
				t.Errorf("%s: %s parsed = %v, want %v", what, r.File, got, want)
			}
		}
		mark()
	}
	mark()
	expect("nothing changed")

	later := time.Now().Add(time.Hour)
	touch := func(path string) {
		t.Helper()
		if err := os.Chtimes(path, later, later); err != nil {
			t.Fatal(err)
		}
	}
	touch(e.path(garden))
	expect("session touched", garden)

	f, err := os.OpenFile(e.path(seeds), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n"); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if err := os.Chtimes(e.path(seeds), info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	expect("session grew, same time", seeds)

	subagents := e.path(project + "/" + gardenID + "/subagents")
	touch(filepath.Join(subagents, "agent-aaa111.jsonl"))
	expect("sub-agent touched", garden)
	writeFile(t, filepath.Join(subagents, "agent-new.jsonl"), prompt("hi"))
	expect("sub-agent added", garden)
	if r := e.row(garden); r.Subagents != 4 {
		t.Errorf("sub-agents = %d", r.Subagents)
	}
	mark()
	if err := os.Remove(filepath.Join(subagents, "agent-new.jsonl")); err != nil {
		t.Fatal(err)
	}
	expect("sub-agent removed", garden)
	writeFile(t, e.path(project+"/"+queuedID+"/subagents/agent-first.jsonl"), prompt("hi"))
	expect("first sub-agent of a session", queued)

	e.prices = append(transcript.PriceData(), '\n')
	expect("other prices", garden, seeds, queued)
	expect("the same prices again")

	if err := os.Remove(e.path(seeds)); err != nil {
		t.Fatal(err)
	}
	e.list()
	if n := e.count("SELECT count(*) FROM summary_cache"); n != 2 {
		t.Errorf("cache rows after a file went = %d", n)
	}
	if n := e.count("SELECT count(*) FROM summary_cache WHERE rel_path = '" + seeds + "'"); n != 0 {
		t.Error("the row of the removed file stayed")
	}
}

func TestListIsCanceled(t *testing.T) {
	e := fixtureEnv(t)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.List(canceled); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
}

func TestFileResolution(t *testing.T) {
	e := fixtureEnv(t)
	outside := t.TempDir()
	writeFile(t, filepath.Join(outside, "far.jsonl"), prompt("hi"))
	writeFile(t, filepath.Join(e.dirs.Root, "beside.jsonl"), prompt("hi"))
	for link, target := range map[string]string{
		"linkdir":                  outside,
		project + "/linked.jsonl":  filepath.Join(outside, "far.jsonl"),
		project + "/aliased.jsonl": e.path(garden),
	} {
		if err := os.Symlink(target, e.path(link)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(e.path("folder.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}

	// ".." that stays inside the root is resolved.
	for _, file := range []string{garden, "x/../" + garden, project + "/./" + gardenID + ".jsonl"} {
		if d, err := e.Detail(ctx, file); err != nil || d.File != garden {
			t.Errorf("%s: %q, %v", file, d.File, err)
		}
	}
	for want, names := range map[error][]string{
		ErrBadFile: {
			"", ".", "..", "../beside.jsonl", "../../beside.jsonl", project + "/../../beside.jsonl",
			"linkdir/far.jsonl", "a\x00.jsonl",
		},
		ErrNotSession: {
			project, project + "/" + gardenID, "notes.txt", project + "/a.b.jsonl",
			project + "/" + gardenID + "/subagents/agent-aaa111.jsonl",
			project + "/linked.jsonl", project + "/aliased.jsonl", "folder.jsonl",
		},
		// An absolute path is taken as one below the root.
		ErrNotFound: {
			"missing.jsonl", "no/dir/x.jsonl", garden + "/x.jsonl",
			filepath.ToSlash(filepath.Join(e.dirs.Root, "beside.jsonl")),
		},
	} {
		for _, file := range names {
			if _, err := e.Detail(ctx, file); !errors.Is(err, want) {
				t.Errorf("Detail(%q) = %v, want %v", file, err, want)
			}
			if err := e.Trash(ctx, file); !errors.Is(err, want) {
				t.Errorf("Trash(%q) = %v, want %v", file, err, want)
			}
		}
	}
	for _, kept := range []string{filepath.Join(outside, "far.jsonl"), filepath.Join(e.dirs.Root, "beside.jsonl"), e.path(garden)} {
		if _, err := os.Stat(kept); err != nil {
			t.Error(err)
		}
	}
	if _, err := os.Stat(e.dirs.Trash); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("something was trashed: %v", err)
	}
	if ErrBadFile.Error() != "bad file" || ErrNotSession.Error() != "not a session file" || ErrNotFound.Error() != "not found" {
		t.Error("the messages of spec 01 section 6 changed")
	}
}

func TestRename(t *testing.T) {
	e := fixtureEnv(t)
	e.exec("INSERT INTO projects (id, name, name_key, created_at) VALUES (1, 'A', 'a', 0)")
	e.exec("INSERT INTO session_meta (id, project_id) VALUES (?, 1)", gardenID)

	long := strings.Repeat("é", 200)
	for name, want := range map[string]string{"  Herbs  ": "Herbs", long: long, "\n trimmed \n": "trimmed", "   ": ""} {
		if err := e.Rename(ctx, gardenID, name); err != nil {
			t.Fatal(err)
		}
		if got := e.row(garden).Name; got != want {
			t.Errorf("name %q = %q", name, got)
		}
	}
	if n := e.count("SELECT count(*) FROM session_meta WHERE project_id = 1 AND updated_at > 0"); n != 1 {
		t.Error("renaming lost the project of the session")
	}
	for _, c := range []struct{ id, name, want string }{
		{gardenID, long + "é", "name too long"},
		{gardenID, "two\nlines", "name must be one line"},
		{gardenID, "two\rlines", "name must be one line"},
		{gardenID, "two lines", "name must be one line"},
		{"", "x", "bad id"},
		{"a.b", "x", "bad id"},
		{"../x", "x", "bad id"},
		{strings.Repeat("a", 101), "x", "bad id"},
	} {
		if err := e.Rename(ctx, c.id, c.name); err == nil || err.Error() != c.want {
			t.Errorf("Rename(%q, %q) = %v, want %q", c.id, c.name, err, c.want)
		}
	}
	// A session that was never recorded gets a record.
	if err := e.Rename(ctx, seedsID, "Seeds"); err != nil || e.row(seeds).Name != "Seeds" {
		t.Errorf("first rename: %v", err)
	}
}

func TestTrash(t *testing.T) {
	e := fixtureEnv(t)
	if err := e.Rename(ctx, gardenID, "kept"); err != nil {
		t.Fatal(err)
	}
	e.exec("INSERT INTO session_tags (session_id, tag) VALUES (?, 't')", gardenID)
	e.exec(`INSERT INTO insights (session_id, kind, content, model, src_size, src_mod, created_at)
		VALUES (?, 'summary', 'x', 'haiku', 0, 0, 0)`, gardenID)
	content, err := os.ReadFile(e.path(garden))
	if err != nil {
		t.Fatal(err)
	}
	e.list()
	if _, err := e.Detail(ctx, garden); err != nil {
		t.Fatal(err)
	}

	if err := e.Trash(ctx, garden); err != nil {
		t.Fatal(err)
	}
	trashed := filepath.Join(e.dirs.Trash, gardenID+".jsonl")
	if got, err := os.ReadFile(trashed); err != nil || string(got) != string(content) {
		t.Errorf("trashed file: %v", err)
	}
	if info, err := os.Stat(e.dirs.Trash); err != nil || info.Mode().Perm() != 0o700 {
		t.Errorf("trash directory: %v, %v", info, err)
	}
	if _, err := os.Stat(e.path(project + "/" + gardenID + "/subagents/agent-aaa111.jsonl")); err != nil {
		t.Errorf("the sub-agents did not stay: %v", err)
	}
	if n := e.count("SELECT count(*) FROM summary_cache WHERE rel_path = '" + garden + "'"); n != 0 {
		t.Error("the cache row stayed")
	}
	if n := e.count("SELECT (SELECT count(*) FROM session_meta) + (SELECT count(*) FROM session_tags) + (SELECT count(*) FROM insights)"); n != 3 {
		t.Errorf("records left = %d, want 3", n)
	}
	if slices.Contains(files(e.list()), garden) {
		t.Error("the trashed session is still listed")
	}
	for name, call := range map[string]func() error{
		"trash again": func() error { return e.Trash(ctx, garden) },
		"detail":      func() error { _, err := e.Detail(ctx, garden); return err },
	} {
		if err := call(); err == nil || err.Error() != "not found" {
			t.Errorf("%s = %v", name, err)
		}
	}

	// Taken names get a number.
	for _, want := range []string{"a.jsonl", "a 2.jsonl", "a 3.jsonl"} {
		e.write("p/a.jsonl", prompt(want))
		if err := e.Trash(ctx, "p/a.jsonl"); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(filepath.Join(e.dirs.Trash, want)); err != nil || !strings.Contains(string(got), want) {
			t.Errorf("%s: %q, %v", want, got, err)
		}
	}
}

func TestTrashAcrossVolumes(t *testing.T) {
	e := newEnv(t)
	mover := NewDirMover(e.dirs.Trash)
	mover.rename = func(from, to string) error {
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: syscall.EXDEV}
	}
	e.Service.src.(*fileSource).mover = mover
	e.write("p/a.jsonl", prompt("hi"))
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(e.path("p/a.jsonl"), old, old); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(e.dirs.Trash, "a.jsonl"), "earlier")

	if err := e.Trash(ctx, "p/a.jsonl"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(e.path("p/a.jsonl")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("source: %v", err)
	}
	copied := filepath.Join(e.dirs.Trash, "a 2.jsonl")
	if got, err := os.ReadFile(copied); err != nil || string(got) != prompt("hi")+"\n" {
		t.Errorf("copy = %q, %v", got, err)
	}
	if info, err := os.Stat(copied); err != nil || !info.ModTime().Equal(old) || info.Mode().Perm() != 0o600 {
		t.Errorf("copy state: %v, %v", info, err)
	}
	if got, err := os.ReadFile(filepath.Join(e.dirs.Trash, "a.jsonl")); err != nil || string(got) != "earlier\n" {
		t.Errorf("the file already in the trash = %q, %v", got, err)
	}

	// When the source cannot be removed, no copy is left behind.
	e.write("locked/b.jsonl", prompt("hi"))
	if err := os.Chmod(e.path("locked"), 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(e.path("locked"), 0o700) })
	if os.Geteuid() == 0 {
		return // root removes files from any directory
	}
	if err := e.Trash(ctx, "locked/b.jsonl"); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("error = %v", err)
	}
	if _, err := os.Stat(e.path("locked/b.jsonl")); err != nil {
		t.Errorf("source: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(e.dirs.Trash, "b.jsonl")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a copy stayed: %v", err)
	}
}

// Whoever works on a session hears of it before the file moves, and only for a
// file that is a session.
func TestTrashTellsFirst(t *testing.T) {
	e := fixtureEnv(t)
	var told []string
	e.BeforeTrash(func(id string) {
		if _, err := os.Stat(e.path(garden)); err != nil {
			t.Errorf("told after the move: %v", err)
		}
		told = append(told, id)
	})
	for _, bad := range []string{"../x.jsonl", "p/missing.jsonl"} {
		if err := e.Trash(ctx, bad); err == nil {
			t.Errorf("%q was trashed", bad)
		}
	}
	if len(told) != 0 {
		t.Errorf("told of %q", told)
	}
	if err := e.Trash(ctx, garden); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(told, []string{gardenID}) {
		t.Errorf("told of %q", told)
	}
}

// A failure of the system's trash reaches the page, and nothing is forgotten.
func TestTrashFailure(t *testing.T) {
	e := fixtureEnv(t)
	e.list()
	e.Service.src.(*fileSource).mover = MoverFunc(func(string) error { return errors.New("no trash here") })
	if err := e.Trash(ctx, garden); err == nil || err.Error() != "no trash here" {
		t.Errorf("error = %v", err)
	}
	if n := e.count("SELECT count(*) FROM summary_cache"); n != 3 {
		t.Errorf("cache rows = %d", n)
	}
}

// snapshot records every file below dir.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var content []byte
		if !d.IsDir() {
			if content, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		found[path] = info.Mode().String() + info.ModTime().String() + string(content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func TestReadingChangesNothing(t *testing.T) {
	e := fixtureEnv(t)
	before := snapshot(t, e.dirs.Sessions)
	for _, r := range e.list() {
		if _, err := e.Detail(ctx, r.File); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Entries(ctx, r.File, 0, 0); err != nil {
			t.Fatal(err)
		}
		if _, err := e.Message(ctx, r.File, "none"); err != nil {
			t.Fatal(err)
		}
	}
	after := snapshot(t, e.dirs.Sessions)
	if len(before) != len(after) {
		t.Fatalf("%d files before, %d after", len(before), len(after))
	}
	for path, state := range before {
		if after[path] != state {
			t.Errorf("%s changed", path)
		}
	}
}
