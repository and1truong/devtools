package store

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ccviewer/internal/testenv"
)

func openT(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func query[T any](t *testing.T, db *sql.DB, q string) T {
	t.Helper()
	var v T
	if err := db.QueryRow(q).Scan(&v); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return v
}

func exec(t *testing.T, db *sql.DB, q string) {
	t.Helper()
	if _, err := db.Exec(q); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func columns(t *testing.T, db *sql.DB, table string) []string {
	t.Helper()
	rows, err := db.Query("SELECT name FROM pragma_table_info(?)", table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return out
}

func TestCreatesSchema(t *testing.T) {
	d := testenv.Isolate(t)
	s := openT(t, d.DB)
	db := s.DB()

	if v := query[int](t, db, "PRAGMA user_version"); v != 4 {
		t.Errorf("user_version = %d", v)
	}
	if v := query[string](t, db, "PRAGMA journal_mode"); v != "wal" {
		t.Errorf("journal_mode = %s", v)
	}
	if v := query[int](t, db, "PRAGMA foreign_keys"); v != 1 {
		t.Errorf("foreign_keys = %d", v)
	}
	if v := query[int](t, db, "PRAGMA busy_timeout"); v != 5000 {
		t.Errorf("busy_timeout = %d", v)
	}
	// FULL: a commit, such as the note of a deleted artifact id, is on disk.
	if v := query[int](t, db, "PRAGMA synchronous"); v != 2 {
		t.Errorf("synchronous = %d", v)
	}

	for table, want := range map[string]string{
		"app_settings":         "name value",
		"deleted_artifact_ids": "id",
		"session_meta":         "id name project_id updated_at",
		"session_tags":         "session_id tag",
		"projects":             "created_at id name name_key",
		"project_aliases":      "alias alias_key project_id",
		"insights":             "content created_at kind model session_id src_mod src_size suggest_json suggest_state",
		"artifacts":            "created_at deleted_at description entry files id kind md_preview_json origin_name size source title updated_at",
		"artifact_tags":        "artifact_id tag",
		"summary_cache":        "cache_version json mtime_ns rel_path size sub_fp",
	} {
		if got := strings.Join(columns(t, db, table), " "); got != want {
			t.Errorf("%s columns = %q, want %q", table, got, want)
		}
	}

	info, err := os.Stat(d.DB)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("database mode = %o", perm)
	}
}

func TestReferences(t *testing.T) {
	d := testenv.Isolate(t)
	db := openT(t, d.DB).DB()

	exec(t, db, "INSERT INTO projects (id, name, name_key, created_at) VALUES (1, 'A', 'a', 0)")
	exec(t, db, "INSERT INTO project_aliases (alias_key, alias, project_id) VALUES ('old', 'Old', 1)")
	exec(t, db, "INSERT INTO session_meta (id, name, project_id) VALUES ('s1', 'kept', 1)")
	exec(t, db, "INSERT INTO artifacts (id, title, kind, entry, created_at, updated_at) VALUES ('x', 'X', 'html', 'index.html', 0, 0)")
	exec(t, db, "INSERT INTO artifact_tags (artifact_id, tag) VALUES ('x', 't')")

	exec(t, db, "DELETE FROM projects WHERE id = 1")
	if n := query[int](t, db, "SELECT count(*) FROM session_meta WHERE name = 'kept' AND project_id IS NULL"); n != 1 {
		t.Error("deleting a project did not return its session to automatic")
	}
	if n := query[int](t, db, "SELECT count(*) FROM project_aliases"); n != 0 {
		t.Error("deleting a project kept its aliases")
	}
	exec(t, db, "DELETE FROM artifacts WHERE id = 'x'")
	if n := query[int](t, db, "SELECT count(*) FROM artifact_tags"); n != 0 {
		t.Error("deleting an artifact kept its tags")
	}
	if n := query[int](t, db, "SELECT count(*) FROM deleted_artifact_ids WHERE id = 'x'"); n != 1 {
		t.Error("deleting an artifact did not note its id")
	}
}

// A database of version 3 keeps its artifacts and notes what it deletes from
// then on.
func TestUpgradeFromV3NotesDeletedArtifacts(t *testing.T) {
	d := testenv.Isolate(t)
	path := filepath.Join(d.Root, "v3.sqlite")
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(context.Background(), raw, migrations[:3]); err != nil {
		t.Fatal(err)
	}
	exec(t, raw, "INSERT INTO artifacts (id, title, kind, entry, created_at, updated_at) VALUES ('x', 'X', 'html', 'index.html', 0, 0)")
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	db := openT(t, path).DB()
	if n := query[int](t, db, "SELECT count(*) FROM artifacts WHERE id = 'x'"); n != 1 {
		t.Fatal("the artifact is gone")
	}
	exec(t, db, "DELETE FROM artifacts WHERE id = 'x'")
	if n := query[int](t, db, "SELECT count(*) FROM deleted_artifact_ids WHERE id = 'x'"); n != 1 {
		t.Error("the id was not noted")
	}
}

func TestReopenKeepsData(t *testing.T) {
	d := testenv.Isolate(t)
	s := openT(t, d.DB)
	exec(t, s.DB(), "INSERT INTO session_tags (session_id, tag) VALUES ('s1', 't')")
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if n := query[int](t, openT(t, d.DB).DB(), "SELECT count(*) FROM session_tags"); n != 1 {
		t.Errorf("rows after reopen = %d", n)
	}
}

func TestUpgradeFromV1KeepsUserData(t *testing.T) {
	d := testenv.Isolate(t)
	path := filepath.Join(d.Root, "v1.sqlite")
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(context.Background(), raw, migrations[:1]); err != nil {
		t.Fatal(err)
	}
	exec(t, raw, "INSERT INTO session_meta (id, name) VALUES ('s1', 'kept')")
	exec(t, raw, "INSERT INTO summary_cache (rel_path, size, mtime_ns, parser_version, json) VALUES ('a.jsonl', 1, 2, 1, '{}')")
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}

	db := openT(t, path).DB()
	if v := query[int](t, db, "PRAGMA user_version"); v != 4 {
		t.Errorf("user_version = %d", v)
	}
	if v := query[string](t, db, "SELECT name FROM session_meta WHERE id = 's1'"); v != "kept" {
		t.Errorf("name = %q", v)
	}
	if n := query[int](t, db, "SELECT count(*) FROM summary_cache"); n != 0 {
		t.Errorf("cache rows = %d", n)
	}
}

func TestNewerSchemaIsRefusedAndUntouched(t *testing.T) {
	d := testenv.Isolate(t)
	path := filepath.Join(d.Root, "newer.sqlite")
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, raw, "CREATE TABLE future (x)")
	exec(t, raw, "PRAGMA user_version = 7")
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	_, err = Open(context.Background(), path)
	var newer *NewerSchemaError
	if !errors.As(err, &newer) {
		t.Fatalf("error = %v", err)
	}
	if got, want := err.Error(), "database schema 7 is newer than this app (4)"; got != want {
		t.Errorf("error = %q, want %q", got, want)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("the newer database was modified")
	}
}

func TestFailedMigrationChangesNothing(t *testing.T) {
	d := testenv.Isolate(t)
	db := openT(t, d.DB).DB()
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	broken := append(migrations, "CREATE TABLE half (x);", "NOT SQL;")
	if err := migrate(context.Background(), db, broken); err == nil {
		t.Fatal("broken migration succeeded")
	}
	if v := query[int](t, db, "PRAGMA user_version"); v != 4 {
		t.Errorf("user_version = %d", v)
	}
	if n := query[int](t, db, "SELECT count(*) FROM sqlite_master WHERE name = 'half'"); n != 0 {
		t.Error("part of the failed upgrade stayed")
	}
}

func TestNotADatabase(t *testing.T) {
	d := testenv.Isolate(t)
	path := filepath.Join(d.Root, "notes.txt")
	content := strings.Repeat("this is not a database\n", 100)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := Open(context.Background(), path); err == nil {
		s.Close()
		t.Fatal("a text file was accepted")
	}
	if got, err := os.ReadFile(path); err != nil || string(got) != content {
		t.Errorf("the file was modified: %v", err)
	}
}

// The path goes into a file URI, where these characters have a meaning.
func TestPathWithURICharacters(t *testing.T) {
	d := testenv.Isolate(t)
	path := filepath.Join(d.Root, "App Support", "a?b#c%20d", "cc viewer.sqlite")
	openT(t, path)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() == 0 {
		t.Error("the schema was written to some other file")
	}
}
