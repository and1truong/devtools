package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ccviewer/internal/testenv"
)

func originKey(t *testing.T, s *Store) []byte {
	t.Helper()
	key, err := s.OriginKey(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// R12: made once, kept across restarts, another for another database, in a file
// of the user alone.
func TestOriginKey(t *testing.T) {
	d := testenv.Isolate(t)
	s := openT(t, d.DB)
	if n := query[int](t, s.DB(), "SELECT count(*) FROM app_settings"); n != 0 {
		t.Errorf("%d settings before the first use", n)
	}
	key := originKey(t, s)
	if len(key) != 32 || bytes.Equal(key, make([]byte, 32)) {
		t.Errorf("a key of %d bytes", len(key))
	}
	if !bytes.Equal(originKey(t, s), key) {
		t.Error("the key changed at the second call")
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	again := openT(t, d.DB)
	if !bytes.Equal(originKey(t, again), key) {
		t.Error("the key changed after reopening")
	}
	if n := query[int](t, again.DB(), "SELECT count(*) FROM app_settings"); n != 1 {
		t.Errorf("%d settings", n)
	}
	if bytes.Equal(originKey(t, openT(t, filepath.Join(d.Root, "other.sqlite"))), key) {
		t.Error("two databases have the same key")
	}
	info, err := os.Stat(d.DB)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("database file: %v %v", info.Mode().Perm(), err)
	}
}

// A damaged key is reported, not replaced, and not told.
func TestOriginKeyDamaged(t *testing.T) {
	d := testenv.Isolate(t)
	s := openT(t, d.DB)
	short := []byte("a value of the wrong length")
	if _, err := s.DB().Exec("INSERT INTO app_settings (name, value) VALUES (?, ?)", originKeyName, short); err != nil {
		t.Fatal(err)
	}
	key, err := s.OriginKey(context.Background())
	if err == nil || key != nil {
		t.Fatalf("accepted: %d bytes, %v", len(key), err)
	}
	if strings.Contains(err.Error(), string(short)) || strings.Contains(err.Error(), hex.EncodeToString(short)) {
		t.Errorf("the error tells the value: %v", err)
	}
	var kept []byte
	if err := s.DB().QueryRow("SELECT value FROM app_settings WHERE name = ?", originKeyName).Scan(&kept); err != nil || !bytes.Equal(kept, short) {
		t.Errorf("replaced: %v", err)
	}
}

// A database of version 2 gets the table and keeps what it had.
func TestOriginKeyUpgradeFromV2(t *testing.T) {
	d := testenv.Isolate(t)
	path := filepath.Join(d.Root, "v2.sqlite")
	migrations, err := loadMigrations()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(context.Background(), raw, migrations[:2]); err != nil {
		t.Fatal(err)
	}
	exec(t, raw, "INSERT INTO session_meta (id, name) VALUES ('s1', 'kept')")
	if err := raw.Close(); err != nil {
		t.Fatal(err)
	}
	s := openT(t, path)
	if v := query[int](t, s.DB(), "PRAGMA user_version"); v != 3 {
		t.Errorf("user_version = %d", v)
	}
	originKey(t, s)
	if v := query[string](t, s.DB(), "SELECT name FROM session_meta WHERE id = 's1'"); v != "kept" {
		t.Errorf("name = %q", v)
	}
}
