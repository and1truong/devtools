// Package projects holds what the user records to group sessions: projects with
// their aliases, the project of a session, and session tags
// (docs/spec/04-projects-tags.md and docs/plan/03-gap-decisions.md G7).
//
// A session belongs to the project the user assigned to it, else to the one its
// working directory points at. Names are compared without regard to case.
package projects

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The errors a page shows as they are.
var (
	ErrBadID       = errors.New("bad id")
	ErrNameEmpty   = errors.New("project name is empty")
	ErrNameLong    = errors.New("project name too long")
	ErrNameInvalid = errors.New("invalid project name")
	ErrExists      = errors.New("project already exists — use Merge")
	ErrNotFound    = errors.New("project not found")
)

// maxNameRunes is the longest name of a registered project.
const maxNameRunes = 80

// SessionRef is what the project of a session depends on.
type SessionRef struct {
	ID  string
	Cwd string
}

// Service manages projects and session tags.
type Service struct {
	db *sql.DB
	// sessions returns every listed session, the last active first.
	sessions func(context.Context) ([]SessionRef, error)
}

// New returns the service. sessions returns every listed session, the last
// active first. It does no I/O.
func New(db *sql.DB, sessions func(context.Context) ([]SessionRef, error)) *Service {
	return &Service{db: db, sessions: sessions}
}

// CleanName returns name as a project can be registered under it: trimmed, one
// line without control characters, 1 to 80 characters.
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", ErrNameEmpty
	case strings.ContainsFunc(name, func(r rune) bool {
		return unicode.IsControl(r) || r == ' ' || r == ' '
	}):
		return "", ErrNameInvalid
	case utf8.RuneCountInString(name) > maxNameRunes:
		return "", ErrNameLong
	}
	return name, nil
}

// key is what makes two project names or aliases the same.
func key(name string) string { return strings.ToLower(strings.TrimSpace(name)) }

// Derive returns the project a working directory points at, "" for none: the
// name of the directory, or for a git worktree below it the name of the
// directory the worktree belongs to.
func Derive(cwd string) string {
	parts := strings.FieldsFunc(filepath.ToSlash(cwd), func(r rune) bool { return r == '/' })
	for i, part := range parts {
		rest := parts[i+1:]
		if part == ".worktrees" && len(rest) >= 1 ||
			part == ".claude" && len(rest) >= 2 && rest[0] == "worktrees" {
			parts = parts[:i]
			break
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return strings.TrimSpace(parts[len(parts)-1])
}

// Querier is a database or a transaction.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// Resolver tells which project sessions belong to, as recorded when it was
// loaded.
type Resolver struct {
	registered map[string]string // key of a name or an alias → project name
	assigned   map[string]string // session id → project name
}

// Load reads the projects, their aliases and what is assigned to the session
// with the id, or to all sessions when id is "".
func Load(ctx context.Context, q Querier, id string) (*Resolver, error) {
	r := &Resolver{registered: map[string]string{}, assigned: map[string]string{}}
	pairs := func(into map[string]string, query string, args ...any) error {
		return each(ctx, q, func(rows *sql.Rows) error {
			var from, to string
			err := rows.Scan(&from, &to)
			into[from] = to
			return err
		}, query, args...)
	}
	// A project's own name comes after the aliases, so that it wins.
	err := errors.Join(
		pairs(r.registered, "SELECT a.alias_key, p.name FROM project_aliases a JOIN projects p ON p.id = a.project_id"),
		pairs(r.registered, "SELECT name_key, name FROM projects"),
		pairs(r.assigned, `SELECT m.id, p.name FROM session_meta m JOIN projects p ON p.id = m.project_id
			WHERE :id IN ('', m.id)`, sql.Named("id", id)),
	)
	return r, err
}

// Effective returns the project of the session with the id and working
// directory, "" for none. derived marks a name that is only that of the
// directory: no project is registered under it.
func (r *Resolver) Effective(id, cwd string) (project string, derived bool) {
	if name, ok := r.assigned[id]; ok {
		return name, false
	}
	name := Derive(cwd)
	if registered, ok := r.registered[key(name)]; ok {
		return registered, false
	}
	return name, name != ""
}

// Assigned reports whether a project was assigned to the session with the id,
// which its working directory then does not decide.
func (r *Resolver) Assigned(id string) bool {
	_, ok := r.assigned[id]
	return ok
}

// each calls scan for every row of the result.
func each(ctx context.Context, q Querier, scan func(*sql.Rows) error, query string, args ...any) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// inTx runs change in one transaction.
func (s *Service) inTx(ctx context.Context, change func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := change(tx); err != nil {
		return err
	}
	return tx.Commit()
}
