// Package sessions finds the transcripts below the sessions root and answers
// what the session screens ask about them: the list, a session, its entries,
// a single message, renaming and moving to Trash
// (docs/plan/03-gap-decisions.md G4 and G5).
//
// Transcripts are only read. The one change made to them is Trash, which moves
// a session file away.
package sessions

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"ccviewer/internal/transcript"
)

// The errors a page shows as they are (spec 01 section 6).
var (
	ErrBadFile    = errors.New("bad file")
	ErrNotSession = errors.New("not a session file")
	ErrNotFound   = errors.New("not found")
	ErrBadID      = errors.New("bad id")
	ErrNameLong   = errors.New("name too long")
	ErrNameLines  = errors.New("name must be one line")
)

// maxNameRunes is the longest name a user can give a session.
const maxNameRunes = 200

const suffix = ".jsonl"

// Service answers for the sessions below one root directory.
type Service struct {
	dir   string
	db    *sql.DB
	trash Mover
	// prices is the price table that cached summaries have to be computed
	// with. Tests replace it.
	prices []byte

	// beforeTrash is told the id of a session about to be moved.
	beforeTrash func(id string)

	scanMu  sync.Mutex // one scan at a time: two would parse the same files
	trashMu sync.Mutex // moves are serialized (spec 02 section 7)
	loaded  loadCache
}

// New returns the service for the sessions below dir, an absolute path, which
// is never created. It does no I/O.
func New(dir string, db *sql.DB, trash Mover) *Service {
	return &Service{dir: dir, db: db, trash: trash, prices: transcript.PriceData()}
}

// root returns the sessions directory with its own symbolic links resolved:
// the root may be one, what is below it is not followed.
func (s *Service) root() string {
	if resolved, err := filepath.EvalSymlinks(s.dir); err == nil {
		return resolved
	}
	return s.dir
}

// location is a session file found from the path a page sent.
type location struct {
	path string // absolute
	rel  string // relative to the root, with forward slashes
	id   string
	info fs.FileInfo
}

// isSkippedDir reports whether files below a directory of this name are never
// sessions.
func isSkippedDir(name string) bool { return name == "subagents" || name == "tool-results" }

func sessionID(name string) (string, bool) {
	id, ok := strings.CutSuffix(name, suffix)
	return id, ok && transcript.ValidID(id)
}

// resolve finds the session file a page names by its path relative to the
// root. ".." is resolved first; a path that leaves the root, directly or
// through a linked directory, is a bad file (docs/plan/02-architecture.md
// section 4).
func (s *Service) resolve(file string) (location, error) {
	var none location
	if file == "" || strings.ContainsRune(file, 0) {
		return none, ErrBadFile
	}
	root := s.root()
	rel, err := filepath.Rel(root, filepath.Join(root, filepath.FromSlash(file)))
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return none, ErrBadFile
	}
	parts := strings.Split(rel, string(filepath.Separator))
	last := len(parts) - 1
	id, ok := sessionID(parts[last])
	if !ok || slices.ContainsFunc(parts[:last], isSkippedDir) {
		return none, ErrNotSession
	}
	path := root
	var info fs.FileInfo
	for i, part := range parts {
		path = filepath.Join(path, part)
		info, err = os.Lstat(path)
		switch {
		case errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR):
			return none, ErrNotFound
		case err != nil:
			return none, err
		case i < last && info.Mode()&fs.ModeSymlink != 0:
			return none, ErrBadFile
		}
	}
	// The scan lists regular files only; a link is not one.
	if !info.Mode().IsRegular() {
		return none, ErrNotSession
	}
	return location{path: path, rel: filepath.ToSlash(rel), id: id, info: info}, nil
}

// ID returns the id of the session a page names by file, checking the path as
// every call that takes one does.
func (s *Service) ID(file string) (string, error) {
	at, err := s.resolve(file)
	return at.id, err
}

// Execer is a database or a transaction.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// CleanName returns name as a session can be given it: trimmed, one line, at
// most 200 characters. It may be empty.
func CleanName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if strings.ContainsAny(name, "\n\r\v\f\u0085\u2028\u2029") {
		return "", ErrNameLines
	}
	if utf8.RuneCountInString(name) > maxNameRunes {
		return "", ErrNameLong
	}
	return name, nil
}

// Rename sets the name the user gives the session with the id; an empty name
// clears it.
func (s *Service) Rename(ctx context.Context, id, name string) error {
	return SetName(ctx, s.db, id, name)
}

// SetName is Rename on db, which may be a transaction.
func SetName(ctx context.Context, db Execer, id, name string) error {
	if !transcript.ValidID(id) {
		return ErrBadID
	}
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO session_meta (id, name, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET name = excluded.name, updated_at = excluded.updated_at`,
		id, name, time.Now().UnixMilli())
	return err
}

// BeforeTrash has fn called with the id of each session about to be moved to
// the Trash, so that what is being made of it can be stopped. Set it before the
// service is used; fn must not block or call Trash.
func (s *Service) BeforeTrash(fn func(id string)) { s.beforeTrash = fn }

// Trash moves the session file to the Trash. Its sub-agents directory stays,
// and so does what the user recorded about it (spec 02 section 7).
func (s *Service) Trash(ctx context.Context, file string) error {
	s.trashMu.Lock()
	defer s.trashMu.Unlock()
	at, err := s.resolve(file)
	if err != nil {
		return err
	}
	if s.beforeTrash != nil {
		s.beforeTrash(at.id)
	}
	if err := s.trash.Move(at.path); err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return ErrNotFound
		}
		return err
	}
	s.loaded.forget(at.path)
	// The file is gone: failing to forget its cached row is not a failure of
	// the move, and the next scan prunes the row anyway.
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), "DELETE FROM summary_cache WHERE rel_path = ?", at.rel); err != nil {
		log.Printf("removing the cached summary of a trashed session: %v", err)
	}
	return nil
}
