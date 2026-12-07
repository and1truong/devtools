// Package store opens the SQLite database and brings its schema up to date.
// The schema version is PRAGMA user_version; there is no downgrade.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite" // the "sqlite" database/sql driver, pure Go
)

// One file per schema version, named NNN_name.sql and numbered from 001
// without gaps.
//
//go:embed migrations/*.sql
var migrationFiles embed.FS

// Store is the app's database.
type Store struct {
	db *sql.DB
}

// DB returns the shared connection pool. Keep write transactions short.
func (s *Store) DB() *sql.DB { return s.db }

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

// NewerSchemaError reports a database written by a newer version of the app.
type NewerSchemaError struct {
	Database, App int
}

func (e *NewerSchemaError) Error() string {
	return fmt.Sprintf("database schema %d is newer than this app (%d)", e.Database, e.App)
}

// Open opens or creates the database at path, an absolute path, and applies
// the pending migrations. A database with a newer schema is left untouched and
// reported as a *NewerSchemaError.
func Open(ctx context.Context, path string) (*Store, error) {
	db, err := open(ctx, path)
	var newer *NewerSchemaError
	if errors.As(err, &newer) {
		return nil, newer
	}
	if err != nil {
		return nil, fmt.Errorf("database %s: %w", path, err)
	}
	return &Store{db: db}, nil
}

func open(ctx context.Context, path string) (*sql.DB, error) {
	if err := create(path); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	if err := setUp(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// create makes an empty database file only the user can read, which SQLite's
// own default would not; its journal files take the same mode.
func create(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	return f.Close()
}

// dsn is the file URI of path with the settings every connection needs.
// journal_mode is not among them: it changes the file, which must not happen
// before the schema version is checked.
func dsn(path string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") { // C:/… on Windows
		p = "/" + p
	}
	query := url.Values{
		"_pragma": {"busy_timeout(5000)", "foreign_keys(1)"},
		"_txlock": {"immediate"},
	}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: query.Encode()}).String()
}

func setUp(ctx context.Context, db *sql.DB) error {
	migrations, err := loadMigrations()
	if err != nil {
		return err
	}
	if err := migrate(ctx, db, migrations); err != nil {
		return err
	}
	// Persistent in the file, so setting it once covers every connection.
	var mode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("cannot use write-ahead logging (journal mode %q)", mode)
	}
	return nil
}

// loadMigrations returns the SQL of each version, version 1 first.
func loadMigrations() ([]string, error) {
	names, err := fs.Glob(migrationFiles, "migrations/*.sql") // sorted
	if err != nil {
		return nil, err
	}
	out := make([]string, len(names))
	for i, name := range names {
		prefix := fmt.Sprintf("migrations/%03d_", i+1)
		if !strings.HasPrefix(name, prefix) {
			return nil, fmt.Errorf("migration %s: expected the name to start with %s", name, prefix)
		}
		data, err := migrationFiles.ReadFile(name)
		if err != nil {
			return nil, err
		}
		out[i] = string(data)
	}
	return out, nil
}

// migrate applies the migrations after the database's version, all in one
// transaction: an upgrade happens completely or not at all.
func migrate(ctx context.Context, db *sql.DB, migrations []string) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var version int
	if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	latest := len(migrations)
	if version > latest {
		return &NewerSchemaError{Database: version, App: latest}
	}
	if version == latest {
		return nil
	}
	for v := version + 1; v <= latest; v++ {
		if _, err := tx.ExecContext(ctx, migrations[v-1]); err != nil {
			return fmt.Errorf("migration %d: %w", v, err)
		}
	}
	// PRAGMA takes no bound parameters.
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", latest)); err != nil {
		return err
	}
	return tx.Commit()
}
