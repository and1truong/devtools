package artifacts

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"ccviewer/internal/artifactfs"
)

// maxSourceBytes is where Source cuts the text of a Markdown artifact, which
// may be as large as a whole upload.
const maxSourceBytes = 4 << 20

// Service manages the artifacts.
type Service struct {
	db *sql.DB
	// items holds one folder per artifact, staging what an import has not
	// finished.
	items      string
	staging    string
	limit      limits
	tsxModules []string
	// mu serializes creation, restore and permanent deletion (spec 09 line 9).
	mu  sync.Mutex
	now func() time.Time
}

// New returns the service of the artifact directory dir. tsxModules are the
// packages a TSX artifact may import. It does no I/O.
func New(db *sql.DB, dir string, tsxModules []string) *Service {
	return &Service{
		db:         db,
		items:      filepath.Join(dir, "items"),
		staging:    filepath.Join(dir, "staging"),
		limit:      defaultLimits,
		tsxModules: append([]string{}, tsxModules...),
		now:        time.Now,
	}
}

// List returns the artifacts in use, their tags and how many are in Trash.
func (s *Service) List(ctx context.Context) (ArtifactList, error) {
	all, err := selectArtifacts(ctx, s.db, "1", "a.created_at DESC, a.id")
	if err != nil {
		return ArtifactList{}, err
	}
	result := ArtifactList{
		Artifacts:  []Artifact{},
		Tags:       []ArtifactTag{},
		ItemsDir:   s.items,
		TSXModules: s.tsxModules,
	}
	counts := map[string]int{}
	for _, a := range all {
		if a.DeletedAt != 0 {
			result.TrashCount++
			continue
		}
		result.Artifacts = append(result.Artifacts, a)
		for _, tag := range a.Tags {
			counts[tag]++
		}
	}
	for name, count := range counts {
		result.Tags = append(result.Tags, ArtifactTag{Name: name, Count: count})
	}
	slices.SortFunc(result.Tags, func(a, b ArtifactTag) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	return result, nil
}

// ListTrash returns the artifacts in Trash, the last moved there first.
func (s *Service) ListTrash(ctx context.Context) ([]Artifact, error) {
	return selectArtifacts(ctx, s.db, "a.deleted_at != 0", "a.deleted_at DESC, a.id")
}

// Get returns the artifact with the id and whether it is in use, in Trash or
// not there. An id that cannot name an artifact is not there either.
func (s *Service) Get(ctx context.Context, id string) (ArtifactView, error) {
	view := ArtifactView{State: StateNotFound, ItemsDir: s.items}
	if !artifactfs.ValidID(id) {
		return view, nil
	}
	a, err := find(ctx, s.db, id)
	if errors.Is(err, ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return ArtifactView{}, err
	}
	view.State, view.Artifact = StateOK, &a
	if a.DeletedAt != 0 {
		view.State = StateTrashed
	}
	return view, nil
}

// Source returns the text of a Markdown artifact, in use or in Trash.
func (s *Service) Source(ctx context.Context, id string) (ArtifactSource, error) {
	var none ArtifactSource
	if !artifactfs.ValidID(id) {
		return none, ErrBadID
	}
	a, err := find(ctx, s.db, id)
	if err != nil {
		return none, err
	}
	if a.Kind != KindMarkdown {
		return none, ErrNotMarkdown
	}
	data, err := s.read(id, entryMarkdown, maxSourceBytes+1)
	if errors.Is(err, fs.ErrNotExist) {
		return none, ErrNotFound
	}
	if err != nil {
		return none, fmt.Errorf("artifact %s: %w", id, err)
	}
	truncated := len(data) > maxSourceBytes
	if truncated {
		// Not in the middle of a character.
		n := maxSourceBytes
		for n > maxSourceBytes-utf8.UTFMax && !utf8.RuneStart(data[n]) {
			n--
		}
		data = data[:n]
	}
	// Bindings cannot carry what is not UTF-8, which an imported file may be.
	return ArtifactSource{Text: strings.ToValidUTF8(string(data), "\uFFFD"), Truncated: truncated}, nil
}

// read returns up to limit bytes of a file of an artifact. What is not there,
// or is not a regular file, is fs.ErrNotExist. The id must be valid.
func (s *Service) read(id, name string, limit int64) ([]byte, error) {
	// os.Root refuses what leads outside it, symlinks included: the first
	// root keeps <id> inside items, the second keeps name inside <id>.
	root, err := os.OpenRoot(s.items)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	item, err := root.OpenRoot(id)
	if err != nil {
		return nil, err
	}
	defer item.Close()
	// Before opening: opening a named pipe would wait for a writer.
	info, err := item.Stat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fs.ErrNotExist
	}
	f, err := item.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}

// change loads the artifact with the id, lets edit alter it and the database,
// and returns it as edit left it, all in one transaction.
func (s *Service) change(ctx context.Context, id string, edit func(*sql.Tx, *Artifact) error) (Artifact, error) {
	var none Artifact
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return none, err
	}
	defer tx.Rollback()
	a, err := find(ctx, tx, id)
	if err != nil {
		return none, err
	}
	if err := edit(tx, &a); err != nil {
		return none, err
	}
	if err := tx.Commit(); err != nil {
		return none, err
	}
	return a, nil
}

// Update changes the title, description and tags of an artifact in use, those
// the patch has. The files and the id stay.
func (s *Service) Update(ctx context.Context, id string, patch ArtifactPatch) (Artifact, error) {
	var none Artifact
	if !artifactfs.ValidID(id) {
		return none, ErrBadID
	}
	var title, description string
	var tags []string
	var err error
	if patch.Title != nil {
		if title, err = cleanTitle(*patch.Title); err != nil {
			return none, err
		}
	}
	if patch.Description != nil {
		if description, err = cleanDescription(*patch.Description); err != nil {
			return none, err
		}
	}
	if patch.Tags != nil {
		if tags, err = cleanTags(*patch.Tags); err != nil {
			return none, err
		}
	}
	return s.change(ctx, id, func(tx *sql.Tx, a *Artifact) error {
		if a.DeletedAt != 0 {
			return ErrInTrash
		}
		if patch == (ArtifactPatch{}) {
			return nil
		}
		if patch.Title != nil {
			a.Title = title
		}
		if patch.Description != nil {
			a.Description = description
		}
		a.UpdatedAt = s.now().UnixMilli()
		if _, err := tx.ExecContext(ctx, "UPDATE artifacts SET title = ?, description = ?, updated_at = ? WHERE id = ?",
			a.Title, a.Description, a.UpdatedAt, id); err != nil {
			return err
		}
		if patch.Tags == nil {
			return nil
		}
		a.Tags = tags
		return replaceTags(ctx, tx, id, tags)
	})
}

// Trash moves an artifact to Trash. Its files stay where they are.
func (s *Service) Trash(ctx context.Context, id string) (Artifact, error) {
	if !artifactfs.ValidID(id) {
		return Artifact{}, ErrBadID
	}
	return s.change(ctx, id, func(tx *sql.Tx, a *Artifact) error {
		if a.DeletedAt != 0 {
			return ErrInTrash
		}
		a.DeletedAt = s.now().UnixMilli()
		_, err := tx.ExecContext(ctx, "UPDATE artifacts SET deleted_at = ? WHERE id = ?", a.DeletedAt, id)
		return err
	})
}

// Restore brings an artifact back from Trash as it was.
func (s *Service) Restore(ctx context.Context, id string) (Artifact, error) {
	if !artifactfs.ValidID(id) {
		return Artifact{}, ErrBadID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.change(ctx, id, func(tx *sql.Tx, a *Artifact) error {
		if a.DeletedAt == 0 {
			return ErrNotInTrash
		}
		a.DeletedAt = 0
		_, err := tx.ExecContext(ctx, "UPDATE artifacts SET deleted_at = 0 WHERE id = ?", id)
		return err
	})
}

// Delete removes an artifact in Trash for good: its folder first, then its
// record. A stop in between leaves a record without files, which a second
// Delete removes. The id stays taken: the database notes it in the statement
// that removes the record (migration 004).
func (s *Service) Delete(ctx context.Context, id string) error {
	if !artifactfs.ValidID(id) {
		return ErrBadID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	a, err := find(ctx, s.db, id)
	if err != nil {
		return err
	}
	if a.DeletedAt == 0 {
		return ErrNotInTrash
	}
	if err := s.removeFiles(id); err != nil {
		return fmt.Errorf("artifact %s: %w", id, err)
	}
	// The files are gone: a caller that gave up must not leave the record.
	_, err = s.db.ExecContext(context.WithoutCancel(ctx), "DELETE FROM artifacts WHERE id = ?", id)
	return err
}

// removeFiles removes the folder of an artifact, which may be missing already.
// A symlink in its place or inside it is removed, not followed. The id must be
// valid.
func (s *Service) removeFiles(id string) error {
	root, err := os.OpenRoot(s.items)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer root.Close()
	return root.RemoveAll(id)
}
