package sessions

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"devtools/core/devin"
	"devtools/core/redact"
	"devtools/core/transcript"
)

// location is a session found by a source: path is the source's own handle
// (the file path, or the id of a Devin session), rel is the key pages use, and
// key is the state that cached summaries and loaded sessions are checked
// against.
type location struct {
	path string
	rel  string
	id   string
	key  fileKey
}

// source is where the sessions of a Service come from: Claude Code transcript
// files, or the database of the Devin CLI.
type source interface {
	// scan returns the sessions of the source.
	scan(ctx context.Context) ([]location, error)
	// resolve finds the session a page names by the key file.
	resolve(file string) (location, error)
	// load parses the session at the location.
	load(ctx context.Context, at location) (*transcript.Session, error)
	// trash moves or hides the session at the location.
	trash(ctx context.Context, at location) error
}

// fileSource reads Claude Code transcripts below one root directory.
type fileSource struct {
	dir   string
	mover Mover
}

// root returns the sessions directory with its own symbolic links resolved:
// the root may be one, what is below it is not followed.
func (f *fileSource) root() string {
	if resolved, err := filepath.EvalSymlinks(f.dir); err == nil {
		return resolved
	}
	return f.dir
}

// scan returns the session files below the root, without following symbolic
// links. A root that is missing, not a directory or unreadable gives no
// sessions and no error (docs/plan/03-gap-decisions.md G4); a directory further
// down that cannot be read is left out.
func (f *fileSource) scan(ctx context.Context) ([]location, error) {
	root := f.root()
	var found []location
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == root {
			return nil
		}
		if err != nil {
			return nil // the walk goes on without it
		}
		if d.IsDir() {
			if isSkippedDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}
		if _, ok := sessionID(d.Name()); !ok || !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil // gone since the directory was read
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		id, _ := sessionID(d.Name())
		found = append(found, location{path: path, rel: filepath.ToSlash(rel), id: id, key: keyOf(path, info)})
		return nil
	})
	return found, err
}

// resolve finds the session file a page names by its path relative to the
// root. ".." is resolved first; a path that leaves the root, directly or
// through a linked directory, is a bad file (docs/plan/02-architecture.md
// section 4).
func (f *fileSource) resolve(file string) (location, error) {
	var none location
	if file == "" || strings.ContainsRune(file, 0) {
		return none, ErrBadFile
	}
	root := f.root()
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
	return location{path: path, rel: filepath.ToSlash(rel), id: id, key: keyOf(path, info)}, nil
}

func (f *fileSource) load(_ context.Context, at location) (*transcript.Session, error) {
	return transcript.Load(at.path)
}

func (f *fileSource) trash(_ context.Context, at location) error {
	return f.mover.Move(at.path)
}

// devinSource reads the sessions of the Devin CLI from its database. The keys
// pages use are the session ids, which have no dot, so that no key of a Devin
// session can be taken for a file of Claude Code.
type devinSource struct {
	db *devin.DB
}

func devinKey(info devin.Info) fileKey {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s\x00%s\x00%s", info.Title, info.Cwd, info.Model)))
	return fileKey{size: info.Nodes, mtime: info.LastActivityAt, sub: fmt.Sprintf("%d/%x", info.MaxRow, sum[:8])}
}

func (d *devinSource) scan(ctx context.Context) ([]location, error) {
	infos, err := d.db.Sessions(ctx)
	if err != nil {
		log.Printf("reading the Devin sessions: %s", redact.String(err.Error()))
		return nil, err
	}
	found := make([]location, 0, len(infos))
	for _, info := range infos {
		found = append(found, location{path: info.ID, rel: info.ID, id: info.ID, key: devinKey(info)})
	}
	return found, nil
}

func (d *devinSource) resolve(file string) (location, error) {
	if !transcript.ValidID(file) {
		return location{}, ErrNotSession
	}
	info, err := d.db.Info(context.Background(), file)
	if errors.Is(err, devin.ErrNotFound) {
		return location{}, ErrNotFound
	}
	if err != nil {
		return location{}, err
	}
	return location{path: info.ID, rel: info.ID, id: info.ID, key: devinKey(info)}, nil
}

func (d *devinSource) load(ctx context.Context, at location) (*transcript.Session, error) {
	session, err := d.db.Load(ctx, at.id)
	if errors.Is(err, devin.ErrNotFound) {
		return nil, ErrNotFound
	}
	return session, err
}

func (d *devinSource) trash(ctx context.Context, at location) error {
	err := d.db.Hide(ctx, at.id)
	if errors.Is(err, devin.ErrNotFound) {
		return ErrNotFound
	}
	return err
}
