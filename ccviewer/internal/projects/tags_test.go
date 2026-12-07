package projects

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func numbered(n int) []string {
	tags := make([]string, n)
	for i := range tags {
		tags[i] = fmt.Sprintf("t%02d", i)
	}
	return tags
}

func TestNormalizeTags(t *testing.T) {
	long := strings.Repeat("é", 41)
	tooLong := `tag "` + long + `" longer than 40 chars`
	for _, c := range []struct {
		in, out []string
		err     string
	}{
		// The example of spec 04 section 2.1.
		{in: []string{"Bug Fix", "bug-fix", " wip ", ""}, out: []string{"bug-fix", "wip"}},
		{in: nil, out: []string{}},
		{in: []string{" ", "\t\n"}, out: []string{}},
		{in: []string{"Zed", "a  \t b", "#C++/Go!", "-x-"}, out: []string{"#c++/go!", "-x-", "a-b", "zed"}},
		{in: []string{strings.Repeat("É", 40)}, out: []string{strings.Repeat("é", 40)}},
		{in: []string{"ok", strings.ToUpper(long)}, err: tooLong},
		{in: numbered(30), out: numbered(30)},
		// Repeats do not count towards the limit.
		{in: append(numbered(30), "T00", ""), out: numbered(30)},
		{in: numbered(31), err: "at most 30 tags"},
		// The length is checked before the number.
		{in: append(numbered(31), long), err: tooLong},
	} {
		out, err := NormalizeTags(c.in)
		if c.err != "" {
			if err == nil || err.Error() != c.err || out != nil {
				t.Errorf("NormalizeTags(%q) = %q, %v", c.in, out, err)
			}
		} else if err != nil || !reflect.DeepEqual(out, c.out) {
			t.Errorf("NormalizeTags(%q) = %#v, %v", c.in, out, err)
		}
	}
}

// listed are sessions of a scan.
func listed(ids ...string) []SessionRef {
	refs := make([]SessionRef, len(ids))
	for i, id := range ids {
		refs[i] = SessionRef{ID: id}
	}
	return refs
}

func (e *env) tag(id string, tags ...string) {
	e.t.Helper()
	if _, err := e.SetSessionTags(ctx, id, tags); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) wantTags(want ...TagCount) {
	e.t.Helper()
	got, err := e.Tags(ctx)
	if err != nil || !slices.Equal(got, want) {
		e.t.Errorf("tags = %+v, %v, want %+v", got, err, want)
	}
}

func (e *env) tagsOf(id string) []string {
	e.t.Helper()
	var tags []string
	err := each(ctx, e.db, func(rows *sql.Rows) error {
		var tag string
		err := rows.Scan(&tag)
		tags = append(tags, tag)
		return err
	}, "SELECT tag FROM session_tags WHERE session_id = ? ORDER BY tag", id)
	if err != nil {
		e.t.Fatal(err)
	}
	return tags
}

func TestSetSessionTags(t *testing.T) {
	e := newEnv(t, listed("one", "two", "three")...)
	// No tags is an empty array, not null.
	if got, err := e.Tags(ctx); err != nil || got == nil || len(got) != 0 {
		t.Errorf("no tags = %#v, %v", got, err)
	}
	// The session does not have to exist.
	got, err := e.SetSessionTags(ctx, "one", []string{"Wip", "bug fix", "wip"})
	if err != nil || !slices.Equal(got.Tags, []string{"bug-fix", "wip"}) {
		t.Fatalf("set = %+v, %v", got, err)
	}
	e.tag("two", "wip", "zed")
	e.tag("three", "wip", "alpha")
	// Most used first, then by name.
	e.wantTags(TagCount{"wip", 3}, TagCount{"alpha", 1}, TagCount{"bug-fix", 1}, TagCount{"zed", 1})

	// All tags are replaced; one no session has leaves the catalog.
	e.tag("one", "zed")
	e.wantTags(TagCount{"wip", 2}, TagCount{"zed", 2}, TagCount{"alpha", 1})
	got, err = e.SetSessionTags(ctx, "one", nil)
	if err != nil || got.Tags == nil || len(got.Tags) != 0 {
		t.Errorf("clearing = %#v, %v", got, err)
	}

	// A refused call changes nothing; a bad id is reported first.
	if _, err := e.SetSessionTags(ctx, "two", numbered(31)); !errors.Is(err, ErrTooManyTags) {
		t.Error(err)
	}
	for _, id := range []string{"", "a/b", "a.jsonl", strings.Repeat("x", 101)} {
		if _, err := e.SetSessionTags(ctx, id, numbered(31)); err == nil || err.Error() != "bad id" {
			t.Errorf("id %q: %v", id, err)
		}
	}
	if got := e.tagsOf("two"); !slices.Equal(got, []string{"wip", "zed"}) {
		t.Errorf("tags of two = %v", got)
	}
}

func TestRenameTag(t *testing.T) {
	e := newEnv(t, listed("one", "two", "three")...)
	e.tag("one", "bug", "wip")
	e.tag("two", "bug")
	e.tag("three", "defect")

	rename := func(name, newName, want string) {
		t.Helper()
		if got, err := e.RenameTag(ctx, name, newName); err != nil || got.Name != want {
			t.Fatalf("RenameTag(%q, %q) = %+v, %v", name, newName, got, err)
		}
	}
	rename("WIP", "In Progress", "in-progress")
	e.wantTags(TagCount{"bug", 2}, TagCount{"defect", 1}, TagCount{"in-progress", 1})
	// The same name after normalization: nothing to do.
	rename("bug", " BUG ", "bug")
	e.wantTags(TagCount{"bug", 2}, TagCount{"defect", 1}, TagCount{"in-progress", 1})
	// An existing name merges, also where a session has both.
	e.tag("two", "bug", "defect")
	rename("bug", "Defect", "defect")
	e.wantTags(TagCount{"defect", 3}, TagCount{"in-progress", 1})
	if got := e.tagsOf("two"); !slices.Equal(got, []string{"defect"}) {
		t.Errorf("tags of two = %v", got)
	}

	long := strings.Repeat("n", 41)
	for _, c := range []struct{ name, newName, err string }{
		{"bug", "x", "tag not found"},
		{" ", "x", "tag not found"},
		{"bug", "", "tag not found"}, // the old name is checked first
		{"defect", "  ", "tag name is empty"},
		{"defect", long, `tag "` + long + `" longer than 40 chars`},
	} {
		if _, err := e.RenameTag(ctx, c.name, c.newName); err == nil || err.Error() != c.err {
			t.Errorf("RenameTag(%q, %q) = %v, want %s", c.name, c.newName, err, c.err)
		}
	}
	e.wantTags(TagCount{"defect", 3}, TagCount{"in-progress", 1})
}

// Only the listed sessions count: a tag of trashed or missing ones is left out,
// and a rename still reaches what is recorded about them.
func TestTagsOfSessionsThatAreNotListed(t *testing.T) {
	e := newEnv(t, listed("one", "two")...)
	e.tag("one", "wip")
	e.tag("two", "wip", "zed")
	e.tag("trashed", "wip", "zed", "old")
	e.wantTags(TagCount{"wip", 2}, TagCount{"zed", 1})

	if _, err := e.RenameTag(ctx, "wip", "doing"); err != nil {
		t.Fatal(err)
	}
	e.wantTags(TagCount{"doing", 2}, TagCount{"zed", 1})
	if got := e.tagsOf("trashed"); !slices.Equal(got, []string{"doing", "old", "zed"}) {
		t.Errorf("tags of the trashed one = %v", got)
	}
	// A tag only orphans have can be renamed too.
	if _, err := e.RenameTag(ctx, "old", "older"); err != nil {
		t.Fatal(err)
	}
	if got := e.tagsOf("trashed"); !slices.Equal(got, []string{"doing", "older", "zed"}) {
		t.Errorf("tags of the trashed one = %v", got)
	}

	// The session comes back, and its tags with it.
	e.refs = listed("one", "two", "trashed")
	e.wantTags(TagCount{"doing", 3}, TagCount{"zed", 2}, TagCount{"older", 1})
	// As the projects, per listed session: two files can have one id.
	e.refs = listed("one", "one")
	e.wantTags(TagCount{"doing", 2})
	e.refs = nil
	if got, err := e.Tags(ctx); err != nil || got == nil || len(got) != 0 {
		t.Errorf("without sessions = %#v, %v", got, err)
	}
}

func TestMergeTags(t *testing.T) {
	e := newEnv(t)
	e.tag("one", "b", "c")
	e.tag("full", numbered(29)...)
	merge := func(id string, tags ...string) error {
		return e.inTx(ctx, func(tx *sql.Tx) error { return MergeTags(ctx, tx, id, tags) })
	}
	if err := merge("one", "C", "A new"); err != nil {
		t.Fatal(err)
	}
	if got := e.tagsOf("one"); !slices.Equal(got, []string{"a-new", "b", "c"}) {
		t.Errorf("tags = %v", got)
	}
	if err := merge("full", "x", "y"); !errors.Is(err, ErrTooManyTags) {
		t.Error(err)
	}
	if got := e.tagsOf("full"); len(got) != 29 {
		t.Errorf("a refused merge left %d tags", len(got))
	}
	if err := merge("a/b", "x"); !errors.Is(err, ErrBadID) {
		t.Error(err)
	}
}
