package artifacts

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
)

// The tables artifacts, artifact_tags and deleted_artifact_ids.

// querier is a database or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// selectArtifacts returns the artifacts that match where, with their tags. The
// order must keep the rows of one artifact together; where and order are
// constants of this package.
func selectArtifacts(ctx context.Context, q querier, where, order string, args ...any) ([]Artifact, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.title, a.description, a.kind, a.entry, a.source,
			a.origin_name, a.size, a.files, a.md_preview_json, a.created_at, a.updated_at, a.deleted_at, t.tag
		FROM artifacts a LEFT JOIN artifact_tags t ON t.artifact_id = a.id
		WHERE `+where+` ORDER BY `+order+`, t.tag`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Artifact{}
	for rows.Next() {
		var a Artifact
		var preview, tag sql.NullString
		if err := rows.Scan(&a.ID, &a.Title, &a.Description, &a.Kind, &a.Entry, &a.Source,
			&a.OriginName, &a.Size, &a.Files, &preview, &a.CreatedAt, &a.UpdatedAt, &a.DeletedAt, &tag); err != nil {
			return nil, err
		}
		if len(list) == 0 || list[len(list)-1].ID != a.ID {
			a.Tags = []string{}
			if preview.Valid {
				p := &MDPreview{}
				// A preview that cannot be read must not hide the artifact.
				if err := json.Unmarshal([]byte(preview.String), p); err != nil {
					log.Printf("preview of artifact %s: %v", a.ID, err)
				} else {
					if p.Heads == nil {
						p.Heads = []string{}
					}
					a.MDPreview = p
				}
			}
			list = append(list, a)
		}
		if tag.Valid {
			last := &list[len(list)-1]
			last.Tags = append(last.Tags, tag.String)
		}
	}
	return list, rows.Err()
}

// find returns the artifact with the id, in use or in Trash.
func find(ctx context.Context, q querier, id string) (Artifact, error) {
	list, err := selectArtifacts(ctx, q, "a.id = ?", "a.id", id)
	if err != nil {
		return Artifact{}, err
	}
	if len(list) == 0 {
		return Artifact{}, ErrNotFound
	}
	return list[0], nil
}

// insert records a new artifact, whose id came from nextID and whose metadata
// is clean.
func insert(ctx context.Context, tx *sql.Tx, a Artifact) error {
	var preview sql.NullString
	if a.MDPreview != nil {
		data, err := json.Marshal(a.MDPreview)
		if err != nil {
			return err
		}
		preview = sql.NullString{String: string(data), Valid: true}
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO artifacts (id, title, description, kind, entry, source,
			origin_name, size, files, md_preview_json, created_at, updated_at, deleted_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Title, a.Description, a.Kind, a.Entry, a.Source,
		a.OriginName, a.Size, a.Files, preview, a.CreatedAt, a.UpdatedAt, a.DeletedAt)
	if err != nil {
		return err
	}
	return replaceTags(ctx, tx, a.ID, a.Tags)
}

func replaceTags(ctx context.Context, tx *sql.Tx, id string, tags []string) error {
	if _, err := tx.ExecContext(ctx, "DELETE FROM artifact_tags WHERE artifact_id = ?", id); err != nil {
		return err
	}
	for _, tag := range tags {
		if _, err := tx.ExecContext(ctx, "INSERT INTO artifact_tags (artifact_id, tag) VALUES (?, ?)", id, tag); err != nil {
			return err
		}
	}
	return nil
}

// nextID returns the first id made of base that is not a page of the app, that
// no record, in use or in Trash, and nothing in items/ has (spec 09 line 19),
// and that no artifact deleted for good had: a new artifact with that id would
// get its origin, and what it stored in the webview (R12). The caller holds mu
// until the artifact is recorded.
func (s *Service) nextID(ctx context.Context, base string) (string, error) {
	for n := 1; ; n++ {
		id := candidateID(base, n)
		if reserved(id) {
			continue
		}
		var taken bool
		err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM artifacts WHERE id = ?1)
			OR EXISTS (SELECT 1 FROM deleted_artifact_ids WHERE id = ?1)`, id).Scan(&taken)
		if err != nil {
			return "", err
		}
		if taken {
			continue
		}
		_, err = os.Lstat(filepath.Join(s.items, id))
		if errors.Is(err, fs.ErrNotExist) {
			return id, nil
		}
		if err != nil {
			return "", err
		}
	}
}
