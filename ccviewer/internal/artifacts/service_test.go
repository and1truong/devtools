package artifacts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"ccviewer/internal/store"
	"ccviewer/internal/testenv"
)

var ctx = context.Background()

// fixture is a service on a temporary database and artifact directory, with a
// clock the test moves.
type fixture struct {
	*Service
	t     *testing.T
	dirs  testenv.Dirs
	clock int64
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	d := testenv.Isolate(t)
	db, err := store.Open(ctx, d.DB)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	f := &fixture{Service: New(db.DB(), d.Artifacts, []string{"react"}), t: t, dirs: d, clock: 1000}
	f.now = func() time.Time { return time.UnixMilli(f.clock) }
	for _, dir := range []string{f.items, f.staging} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fixture) write(path, content string) {
	f.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// add records an artifact with one file, as an import will.
func (f *fixture) add(base, kind string, content string, tags ...string) Artifact {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	id, err := f.nextID(ctx, base)
	if err != nil {
		f.t.Fatal(err)
	}
	f.clock++
	clean, err := cleanTags(tags)
	if err != nil {
		f.t.Fatal(err)
	}
	a := Artifact{
		ID: id, Title: "Title of " + id, Tags: clean, Kind: kind, Entry: "index." + kind,
		Source: SourceFile, OriginName: base, Size: int64(len(content)), Files: 1,
		CreatedAt: f.clock, UpdatedAt: f.clock,
	}
	if kind == KindMarkdown {
		p := markdownPreview([]byte(content))
		a.MDPreview = &p
	}
	f.write(filepath.Join(f.items, id, a.Entry), content)
	tx, err := f.db.BeginTx(ctx, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	defer tx.Rollback()
	if err := insert(ctx, tx, a); err != nil {
		f.t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		f.t.Fatal(err)
	}
	return a
}

func (f *fixture) count(query string, args ...any) (n int) {
	f.t.Helper()
	if err := f.db.QueryRow(query, args...).Scan(&n); err != nil && !errors.Is(err, sql.ErrNoRows) {
		f.t.Fatal(err)
	}
	return n
}

func ids(list []Artifact) []string {
	out := []string{}
	for _, a := range list {
		out = append(out, a.ID)
	}
	return out
}

func asJSON(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestNextID(t *testing.T) {
	f := newFixture(t)
	next := func(base string) string {
		t.Helper()
		id, err := f.nextID(ctx, base)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	if got := next("report"); got != "report" {
		t.Errorf("free base: %s", got)
	}
	for _, word := range []string{"new", "trash"} {
		if got := next(word); got != word+"-2" {
			t.Errorf("reserved %s: %s", word, got)
		}
	}
	f.add("report", KindHTML, "x")
	if got := next("report"); got != "report-2" {
		t.Errorf("taken: %s", got)
	}
	// A trashed artifact keeps its id, also when its folder is gone.
	second := f.add("report", KindHTML, "x")
	if _, err := f.Trash(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(f.items, second.ID)); err != nil {
		t.Fatal(err)
	}
	// A folder, a file and a dangling link in items/ take theirs too.
	f.write(filepath.Join(f.items, "report-3", "x"), "x")
	f.write(filepath.Join(f.items, "report-4"), "x")
	if err := os.Symlink(filepath.Join(f.dirs.Root, "nowhere"), filepath.Join(f.items, "report-5")); err != nil {
		t.Fatal(err)
	}
	if got := next("report"); got != "report-6" {
		t.Errorf("after records and entries: %s", got)
	}
	long := strings.Repeat("a", 64)
	f.add(long, KindHTML, "x")
	if got := next(long); got != strings.Repeat("a", 62)+"-2" {
		t.Errorf("long base: %s", got)
	}
}

func TestList(t *testing.T) {
	f := newFixture(t)
	empty, err := f.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"artifacts":[],"tags":[],"trashCount":0,"itemsDir":` + asJSON(t, f.items) + `,"tsxModules":["react"]}`
	if got := asJSON(t, empty); got != want {
		t.Errorf("empty list = %s", got)
	}
	trash, err := f.ListTrash(ctx)
	if err != nil || asJSON(t, trash) != "[]" {
		t.Errorf("empty trash = %v, %v", trash, err)
	}

	f.add("a", KindHTML, "x", "zeta", "beta")
	f.add("b", KindMarkdown, "# Head\ntext\n", "beta")
	f.add("c", KindTSX, "x")
	f.add("d", KindHTML, "x", "gone", "beta")
	f.add("e", KindHTML, "x")
	f.clock = 5000
	for _, id := range []string{"e", "d"} {
		if _, err := f.Trash(ctx, id); err != nil {
			t.Fatal(err)
		}
		f.clock++
	}
	list, err := f.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(list.Artifacts); !slices.Equal(got, []string{"c", "b", "a"}) {
		t.Errorf("listed %v", got)
	}
	if got := asJSON(t, list.Tags); got != `[{"name":"beta","count":2},{"name":"zeta","count":1}]` {
		t.Errorf("tags = %s", got)
	}
	if list.TrashCount != 2 {
		t.Errorf("trash count = %d", list.TrashCount)
	}
	a := list.Artifacts[2]
	if !slices.Equal(a.Tags, []string{"beta", "zeta"}) {
		t.Errorf("tags of a = %v", a.Tags)
	}
	// Never null, and deletedAt and mdPreview left out where they do not apply.
	got := asJSON(t, list.Artifacts[0])
	if !strings.Contains(got, `"tags":[]`) || strings.Contains(got, "deletedAt") || strings.Contains(got, "mdPreview") {
		t.Errorf("c = %s", got)
	}
	if got := asJSON(t, list.Artifacts[1].MDPreview); got != `{"title":"Head","heads":[],"para":"text"}` {
		t.Errorf("preview = %s", got)
	}
	trash, err = f.ListTrash(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := ids(trash); !slices.Equal(got, []string{"d", "e"}) || trash[0].DeletedAt != 5001 {
		t.Errorf("trash = %v", trash)
	}
}

func TestGet(t *testing.T) {
	f := newFixture(t)
	f.add("a", KindHTML, "x", "t")
	view, err := f.Get(ctx, "a")
	if err != nil || view.State != StateOK || view.Artifact == nil || view.Artifact.ID != "a" || view.ItemsDir != f.items {
		t.Errorf("in use: %+v, %v", view, err)
	}
	if _, err := f.Trash(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	view, err = f.Get(ctx, "a")
	if err != nil || view.State != StateTrashed || view.Artifact == nil || view.Artifact.DeletedAt == 0 {
		t.Errorf("trashed: %+v, %v", view, err)
	}
	for _, id := range []string{"b", "", "new", "../a", "A"} {
		view, err = f.Get(ctx, id)
		if err != nil || view.State != StateNotFound || view.Artifact != nil {
			t.Errorf("Get(%q) = %+v, %v", id, view, err)
		}
	}
}

// A malformed id is refused before the database or the disk is touched.
func TestBadID(t *testing.T) {
	s := New(nil, filepath.Join(t.TempDir(), "none"), nil)
	for _, id := range []string{"", "new", "trash", "A", "-a", "a-", "..", "a/b", "../a", strings.Repeat("a", 65)} {
		_, errSource := s.Source(ctx, id)
		_, errUpdate := s.Update(ctx, id, ArtifactPatch{})
		_, errTrash := s.Trash(ctx, id)
		_, errRestore := s.Restore(ctx, id)
		for i, err := range []error{errSource, errUpdate, errTrash, errRestore, s.Delete(ctx, id)} {
			if !errors.Is(err, ErrBadID) {
				t.Errorf("call %d with %q: %v", i, id, err)
			}
		}
		if view, err := s.Get(ctx, id); err != nil || view.State != StateNotFound {
			t.Errorf("Get(%q) = %+v, %v", id, view, err)
		}
	}
}

func TestMissingArtifact(t *testing.T) {
	f := newFixture(t)
	_, errSource := f.Source(ctx, "nope")
	_, errUpdate := f.Update(ctx, "nope", ArtifactPatch{})
	_, errTrash := f.Trash(ctx, "nope")
	_, errRestore := f.Restore(ctx, "nope")
	for i, err := range []error{errSource, errUpdate, errTrash, errRestore, f.Delete(ctx, "nope")} {
		if !errors.Is(err, ErrNotFound) {
			t.Errorf("call %d: %v", i, err)
		}
	}
}

func TestSource(t *testing.T) {
	f := newFixture(t)
	const doc = "# Title\r\n\r\nbody <script>\n"
	f.add("doc", KindMarkdown, doc)
	f.add("page", KindHTML, "x")
	check := func(want string) {
		t.Helper()
		got, err := f.Source(ctx, "doc")
		if err != nil || got.Text != want || got.Truncated {
			t.Errorf("source = %q, %v", got.Text, err)
		}
	}
	check(doc)
	if _, err := f.Trash(ctx, "doc"); err != nil {
		t.Fatal(err)
	}
	check(doc)
	if _, err := f.Source(ctx, "page"); !errors.Is(err, ErrNotMarkdown) {
		t.Errorf("html: %v", err)
	}

	entry := filepath.Join(f.items, "doc", entryMarkdown)
	if err := os.Remove(entry); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Source(ctx, "doc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing file: %v", err)
	}
	// A folder in its place is not a file.
	if err := os.Mkdir(entry, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Source(ctx, "doc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("a folder: %v", err)
	}
	if err := os.RemoveAll(filepath.Join(f.items, "doc")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Source(ctx, "doc"); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing folder: %v", err)
	}
}

// Neither a linked entry nor a linked folder leads outside the artifact.
func TestSourceDoesNotFollowLinksOut(t *testing.T) {
	f := newFixture(t)
	outside := filepath.Join(f.dirs.Root, "outside")
	f.write(filepath.Join(outside, entryMarkdown), "SECRET")
	for _, id := range []string{"entry", "folder"} {
		f.add(id, KindMarkdown, "x")
		if err := os.RemoveAll(filepath.Join(f.items, id)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(f.items, "entry"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(outside, entryMarkdown), filepath.Join(f.items, "entry", entryMarkdown)); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.items, "folder")); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"entry", "folder"} {
		got, err := f.Source(ctx, id)
		if err == nil || got.Text != "" {
			t.Errorf("%s: %q, %v", id, got.Text, err)
		}
	}
}

func TestSourceIsBounded(t *testing.T) {
	f := newFixture(t)
	// Three bytes a character, so the limit falls inside one.
	f.add("big", KindMarkdown, strings.Repeat("ữ", maxSourceBytes/3+10))
	got, err := f.Source(ctx, "big")
	if err != nil {
		t.Fatal(err)
	}
	if !got.Truncated || len(got.Text) != maxSourceBytes/3*3 || !utf8.ValidString(got.Text) {
		t.Errorf("%d bytes, truncated %v", len(got.Text), got.Truncated)
	}
	f.add("exact", KindMarkdown, strings.Repeat("a", maxSourceBytes))
	got, err = f.Source(ctx, "exact")
	if err != nil || got.Truncated || len(got.Text) != maxSourceBytes {
		t.Errorf("at the limit: %d bytes, truncated %v, %v", len(got.Text), got.Truncated, err)
	}
}

func TestUpdate(t *testing.T) {
	f := newFixture(t)
	before := f.add("a", KindHTML, "content", "old")
	str := func(s string) *string { return &s }

	f.clock = 9000
	got, err := f.Update(ctx, "a", ArtifactPatch{
		Title:       str("  New title "),
		Description: str("line\r\ntwo"),
		Tags:        &[]string{"B b", "a"},
	})
	if err != nil {
		t.Fatal(err)
	}
	// The id and what describes the files stay.
	want := before
	want.Title, want.Description, want.Tags, want.UpdatedAt = "New title", "line\ntwo", []string{"a", "b-b"}, 9000
	if asJSON(t, got) != asJSON(t, want) {
		t.Errorf("updated = %s\nwant      %s", asJSON(t, got), asJSON(t, want))
	}
	view, err := f.Get(ctx, "a")
	if err != nil || asJSON(t, view.Artifact) != asJSON(t, want) {
		t.Errorf("stored = %s, %v", asJSON(t, view.Artifact), err)
	}
	if data, err := os.ReadFile(filepath.Join(f.items, "a", "index.html")); err != nil || string(data) != "content" {
		t.Errorf("the file changed: %q, %v", data, err)
	}

	// A field left out stays; an empty one is cleared.
	f.clock = 9100
	got, err = f.Update(ctx, "a", ArtifactPatch{Description: str("")})
	if err != nil || got.Title != "New title" || got.Description != "" || len(got.Tags) != 2 || got.UpdatedAt != 9100 {
		t.Errorf("one field: %s, %v", asJSON(t, got), err)
	}
	got, err = f.Update(ctx, "a", ArtifactPatch{Tags: &[]string{}})
	if err != nil || got.Tags == nil || len(got.Tags) != 0 || f.count("SELECT count(*) FROM artifact_tags") != 0 {
		t.Errorf("no tags: %s, %v", asJSON(t, got), err)
	}
	f.clock = 9200
	got, err = f.Update(ctx, "a", ArtifactPatch{})
	if err != nil || got.UpdatedAt != 9100 {
		t.Errorf("empty patch: %s, %v", asJSON(t, got), err)
	}

	// A refused field changes nothing.
	for _, c := range []struct {
		patch ArtifactPatch
		want  string
	}{
		{ArtifactPatch{Title: str(" ")}, "title is required"},
		{ArtifactPatch{Title: str("a\nb")}, "title must be one line"},
		{ArtifactPatch{Title: str("ok"), Description: str(strings.Repeat("x", 2001))}, "description is too long (limit 2000 characters)"},
		{ArtifactPatch{Title: str("ok"), Tags: &[]string{strings.Repeat("x", 41)}}, `tag "` + strings.Repeat("x", 41) + `" longer than 40 chars`},
	} {
		if _, err := f.Update(ctx, "a", c.patch); err == nil || err.Error() != c.want {
			t.Errorf("error = %v, want %s", err, c.want)
		}
	}
	view, err = f.Get(ctx, "a")
	if err != nil || view.Artifact.Title != "New title" {
		t.Errorf("after refusals: %+v, %v", view.Artifact, err)
	}
}

func TestTrashAndRestore(t *testing.T) {
	f := newFixture(t)
	before := f.add("a", KindHTML, "x", "t")
	if _, err := f.Restore(ctx, "a"); !errors.Is(err, ErrNotInTrash) {
		t.Errorf("restore of one in use: %v", err)
	}
	if err := f.Delete(ctx, "a"); !errors.Is(err, ErrNotInTrash) {
		t.Errorf("delete of one in use: %v", err)
	}
	if !exists(filepath.Join(f.items, "a", "index.html")) {
		t.Fatal("a refused delete removed the files")
	}
	f.clock = 7000
	got, err := f.Trash(ctx, "a")
	if err != nil || got.DeletedAt != 7000 || got.UpdatedAt != before.UpdatedAt {
		t.Errorf("trashed = %s, %v", asJSON(t, got), err)
	}
	if !exists(filepath.Join(f.items, "a", "index.html")) {
		t.Error("Trash is a soft delete: the files stay")
	}
	if _, err := f.Trash(ctx, "a"); !errors.Is(err, ErrInTrash) {
		t.Errorf("trash twice: %v", err)
	}
	title := "other"
	if _, err := f.Update(ctx, "a", ArtifactPatch{Title: &title}); !errors.Is(err, ErrInTrash) {
		t.Errorf("update in Trash: %v", err)
	}
	got, err = f.Restore(ctx, "a")
	if err != nil || asJSON(t, got) != asJSON(t, before) {
		t.Errorf("restored = %s, %v", asJSON(t, got), err)
	}
}

func TestDelete(t *testing.T) {
	f := newFixture(t)
	f.add("a", KindHTML, "x", "t")
	f.add("b", KindHTML, "x", "t")
	// A link inside the folder is removed, not what it points at.
	outside := filepath.Join(f.dirs.Root, "outside", "keep.txt")
	f.write(outside, "keep")
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(f.items, "a", "link")); err != nil {
		t.Fatal(err)
	}
	f.write(filepath.Join(f.items, "a", "sub", "deep.txt"), "x")
	if _, err := f.Trash(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(f.items, "a")) || !exists(outside) || !exists(filepath.Join(f.items, "b")) {
		t.Error("the wrong files were removed")
	}
	if n := f.count("SELECT count(*) FROM artifacts WHERE id = 'a'"); n != 0 {
		t.Error("the record is still there")
	}
	if n := f.count("SELECT count(*) FROM artifact_tags WHERE artifact_id = 'a'"); n != 0 {
		t.Error("its tags are still there")
	}
	if n := f.count("SELECT count(*) FROM artifact_tags"); n != 1 {
		t.Errorf("%d tags left", n)
	}
	if err := f.Delete(ctx, "a"); !errors.Is(err, ErrNotFound) {
		t.Errorf("delete twice: %v", err)
	}
}

// A run that stopped between the two steps left a record without files.
func TestDeleteWithoutFiles(t *testing.T) {
	for _, remove := range []string{"folder", "items"} {
		f := newFixture(t)
		f.add("a", KindHTML, "x")
		if _, err := f.Trash(ctx, "a"); err != nil {
			t.Fatal(err)
		}
		gone := filepath.Join(f.items, "a")
		if remove == "items" {
			gone = f.items
		}
		if err := os.RemoveAll(gone); err != nil {
			t.Fatal(err)
		}
		if err := f.Delete(ctx, "a"); err != nil {
			t.Errorf("missing %s: %v", remove, err)
		}
		if n := f.count("SELECT count(*) FROM artifacts"); n != 0 {
			t.Errorf("missing %s: the record is still there", remove)
		}
		if n := f.count("SELECT count(*) FROM deleted_artifact_ids WHERE id = 'a'"); n != 1 {
			t.Errorf("missing %s: the id was not noted", remove)
		}
	}
}

// The record goes and the id is noted, or neither.
func TestDeleteKeepsRecordWhenIDCannotBeNoted(t *testing.T) {
	f := newFixture(t)
	f.add("a", KindHTML, "x")
	if _, err := f.Trash(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Exec("CREATE TRIGGER refuse BEFORE INSERT ON deleted_artifact_ids BEGIN SELECT RAISE(ABORT, 'refused'); END"); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(ctx, "a"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("got %v", err)
	}
	if n := f.count("SELECT count(*) FROM artifacts WHERE id = 'a'"); n != 1 {
		t.Error("the record is gone")
	}
	// A second Delete, once the cause is gone.
	if _, err := f.db.Exec("DROP TRIGGER refuse"); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if n := f.count("SELECT count(*) FROM deleted_artifact_ids WHERE id = 'a'"); n != 1 {
		t.Error("the id was not noted")
	}
}

// When the folder cannot be removed, the record stays, to try again.
func TestDeleteKeepsRecordWhenFilesStay(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("permissions do not stop root")
	}
	f := newFixture(t)
	f.add("a", KindHTML, "x")
	if _, err := f.Trash(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(f.items, "a")
	if err := os.Chmod(folder, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(folder, 0o700) })
	if err := f.Delete(ctx, "a"); err == nil {
		t.Fatal("deleted a folder that cannot be")
	}
	if n := f.count("SELECT count(*) FROM artifacts"); n != 1 {
		t.Error("the record is gone")
	}
}

// The id of an artifact deleted for good is never given again: its host is made
// of the id, and the webview keeps what was stored under that host (R1, R12).
func TestDeletedIDIsNeverReused(t *testing.T) {
	f := newFixture(t)
	page := f.file("page.html", "x")
	create := func(title, slug string) string {
		t.Helper()
		created, err := f.Create(ctx, ArtifactCreate{Paths: []string{page}, Title: title, Slug: slug})
		if err != nil {
			t.Fatal(err)
		}
		return created.Artifact.ID
	}
	remove := func(id string) {
		t.Helper()
		if _, err := f.Trash(ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := f.Delete(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if got := create("Todo App", ""); got != "todo-app" {
		t.Fatalf("first: %s", got)
	}
	remove("todo-app")
	// Made of the title.
	if got := create("Todo App", ""); got != "todo-app-2" {
		t.Errorf("same title: %s", got)
	}
	// Asked for by the page.
	if got := create("Other", "todo-app"); got != "todo-app-3" {
		t.Errorf("requested slug: %s", got)
	}
	// A numbered id is retired like any other, whichever way it is reached.
	remove("todo-app-2")
	if got := create("Todo App", ""); got != "todo-app-4" {
		t.Errorf("after a numbered one: %s", got)
	}
	remove("todo-app-3")
	if got := create("Other", "todo-app-3"); got != "todo-app-3-2" {
		t.Errorf("requested numbered slug: %s", got)
	}
	// A base cut to make room for its number.
	long := strings.Repeat("a", 64)
	create("Long", long)
	remove(long)
	cut := create("Long", long)
	if cut != strings.Repeat("a", 62)+"-2" {
		t.Errorf("long: %s", cut)
	}
	remove(cut)
	if got := create("Long", long); got != strings.Repeat("a", 62)+"-3" {
		t.Errorf("long again: %s", got)
	}
}

// A new run knows what an earlier one deleted.
func TestDeletedIDIsKept(t *testing.T) {
	f := newFixture(t)
	f.add("a", KindHTML, "x")
	if _, err := f.Trash(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if err := f.Delete(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(ctx, f.dirs.DB)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	again := New(db.DB(), f.dirs.Artifacts, nil)
	if id, err := again.nextID(ctx, "a"); err != nil || id != "a-2" {
		t.Errorf("after reopening: %q %v", id, err)
	}
}

// Restore and permanent deletion take the same lock (spec 09 line 9).
func TestRestoreAndDeleteShareALock(t *testing.T) {
	f := newFixture(t)
	f.add("a", KindHTML, "x")
	waitsForLock := func(name string, call func() error) {
		t.Helper()
		if _, err := f.Trash(ctx, "a"); err != nil {
			t.Fatal(err)
		}
		f.mu.Lock()
		done := make(chan error, 1)
		go func() { done <- call() }()
		select {
		case err := <-done:
			f.mu.Unlock()
			t.Fatalf("%s did not wait for the lock: %v", name, err)
		case <-time.After(100 * time.Millisecond):
		}
		f.mu.Unlock()
		if err := <-done; err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	waitsForLock("restore", func() error { _, err := f.Restore(ctx, "a"); return err })
	// Last: nothing is left after it.
	waitsForLock("delete", func() error { return f.Delete(ctx, "a") })
}
