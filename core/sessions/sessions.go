// Package sessions finds the transcripts of Claude Code below the sessions
// root, and the sessions of the Devin CLI in its database, and answers what
// the session screens ask about them: the list, a session, its entries, a
// single message, renaming and moving to Trash (docs/plan/03-gap-decisions.md
// G4 and G5).
//
// Transcripts are only read. The one change made to them is Trash, which moves
// a Claude Code session file away, or hides a Devin session in the Devin
// database.
package sessions

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"log"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"devtools/core/devin"
	"devtools/core/transcript"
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

// Service answers for the sessions of one source: Claude Code transcripts
// below a root directory, or the sessions of the Devin CLI.
type Service struct {
	src source
	db  *sql.DB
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
	return newService(&fileSource{dir: dir, mover: trash}, db)
}

// NewDevin returns the service for the sessions of the Devin CLI database. It
// does no I/O.
func NewDevin(d *devin.DB, db *sql.DB) *Service {
	return newService(&devinSource{db: d}, db)
}

func newService(src source, db *sql.DB) *Service {
	return &Service{src: src, db: db, prices: transcript.PriceData()}
}

// isSkippedDir reports whether files below a directory of this name are never
// sessions.
func isSkippedDir(name string) bool { return name == "subagents" || name == "tool-results" }

func sessionID(name string) (string, bool) {
	id, ok := strings.CutSuffix(name, suffix)
	return id, ok && transcript.ValidID(id)
}

func (s *Service) resolve(file string) (location, error) { return s.src.resolve(file) }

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

// Trash moves a Claude Code session file to the Trash, or hides a Devin
// session in the Devin database. A Claude Code session's sub-agents directory
// stays, and so does what the user recorded about it (spec 02 section 7).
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
	if err := s.src.trash(ctx, at); err != nil {
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrNotFound) {
			return ErrNotFound
		}
		return err
	}
	s.loaded.forget(at.path)
	// The session is gone: failing to forget its cached row is not a failure
	// of the move, and the next scan prunes the row anyway.
	if _, err := s.db.ExecContext(context.WithoutCancel(ctx), "DELETE FROM summary_cache WHERE rel_path = ?", at.rel); err != nil {
		log.Printf("removing the cached summary of a trashed session: %v", err)
	}
	return nil
}
