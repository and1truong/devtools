package projects

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"ccviewer/internal/transcript"
)

// Project is one project of the list.
type Project struct {
	Name string `json:"name"`
	// Count is the number of sessions whose project this is.
	Count int `json:"count"`
	// Registered is false for a name that only comes from working directories;
	// such a project has no ID.
	Registered bool  `json:"registered"`
	ID         int64 `json:"id,omitempty"`
}

// ProjectName is the name a project has after a change.
type ProjectName struct {
	Name string `json:"name"`
}

// registered is a row of projects.
type registered struct {
	id   int64
	name string
}

// List returns the registered projects and those that only come from working
// directories, the most used first.
func (s *Service) List(ctx context.Context) ([]Project, error) {
	refs, err := s.sessions(ctx)
	if err != nil {
		return nil, err
	}
	resolver, err := Load(ctx, s.db, "")
	if err != nil {
		return nil, err
	}
	byKey := map[string]*Project{}
	err = each(ctx, s.db, func(rows *sql.Rows) error {
		p := &Project{Registered: true}
		err := rows.Scan(&p.ID, &p.Name)
		byKey[key(p.Name)] = p
		return err
	}, "SELECT id, name FROM projects")
	if err != nil {
		return nil, err
	}
	for _, ref := range refs {
		name, _ := resolver.Effective(ref.ID, ref.Cwd)
		if name == "" {
			continue
		}
		p := byKey[key(name)]
		if p == nil {
			// The last active session says how the name is written.
			p = &Project{Name: name}
			byKey[key(name)] = p
		}
		p.Count++
	}
	list := make([]Project, 0, len(byKey))
	for _, p := range byKey {
		list = append(list, *p)
	}
	slices.SortFunc(list, func(a, b Project) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(key(a.Name), key(b.Name)))
	})
	return list, nil
}

// Known reports whether name is that of a registered project, its aliases
// included, or the one some session's working directory points at
// (spec 03 section 8.1).
func (s *Service) Known(ctx context.Context, name string) (bool, error) {
	want := key(name)
	if want == "" {
		return false, nil
	}
	resolver, err := Load(ctx, s.db, "")
	if err != nil {
		return false, err
	}
	if _, ok := resolver.registered[want]; ok {
		return true, nil
	}
	refs, err := s.sessions(ctx)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(refs, func(ref SessionRef) bool { return key(Derive(ref.Cwd)) == want }), nil
}

// SetSessionProject assigns the session with the id to the project with the
// name or alias, which is registered if new. "" returns the session to the
// project of its working directory.
func (s *Service) SetSessionProject(ctx context.Context, id, name string) error {
	return s.inTx(ctx, func(tx *sql.Tx) error {
		if name != "" {
			return AssignProject(ctx, tx, id, name)
		}
		if !transcript.ValidID(id) {
			return ErrBadID
		}
		_, err := tx.ExecContext(ctx, "UPDATE session_meta SET project_id = NULL, updated_at = ? WHERE id = ?",
			time.Now().UnixMilli(), id)
		return err
	})
}

// AssignProject is SetSessionProject with a name, as part of a transaction.
func AssignProject(ctx context.Context, tx *sql.Tx, id, name string) error {
	if !transcript.ValidID(id) {
		return ErrBadID
	}
	name, err := CleanName(name)
	if err != nil {
		return err
	}
	p, err := find(ctx, tx, name)
	if err != nil {
		return err
	}
	if p == nil {
		if p, err = create(ctx, tx, name); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO session_meta (id, project_id, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (id) DO UPDATE SET project_id = excluded.project_id, updated_at = excluded.updated_at`,
		id, p.id, time.Now().UnixMilli())
	return err
}

// Rename gives the project with the name or alias another name; the old one
// stays as an alias, so that sessions keep following it. A project that only
// comes from working directories is registered by this. A name another project
// has is refused: that is what Merge is for.
func (s *Service) Rename(ctx context.Context, name, newName string) (ProjectName, error) {
	var none ProjectName
	name = strings.TrimSpace(name)
	if name == "" {
		return none, ErrNameEmpty
	}
	newName, err := CleanName(newName)
	if err != nil {
		return none, err
	}
	// Before the transaction: listing the sessions writes to the database too.
	refs, err := s.sessions(ctx)
	if err != nil {
		return none, err
	}
	err = s.inTx(ctx, func(tx *sql.Tx) error {
		p, err := find(ctx, tx, name)
		if err != nil {
			return err
		}
		old := name
		if p != nil {
			old = p.name
		}
		if newName == old {
			return nil
		}
		if err := free(ctx, tx, refs, p, old, newName); err != nil {
			return err
		}
		if p == nil {
			if p, err = create(ctx, tx, newName); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, "UPDATE projects SET name = ?, name_key = ? WHERE id = ?",
				newName, key(newName), p.id); err != nil {
				return err
			}
			// Going back to a former name: it is no longer an alias.
			if _, err := tx.ExecContext(ctx, "DELETE FROM project_aliases WHERE alias_key = ?", key(newName)); err != nil {
				return err
			}
		}
		if key(old) == key(newName) {
			return nil
		}
		return addAlias(ctx, tx, old, p.id)
	})
	if err != nil {
		return none, err
	}
	return ProjectName{Name: newName}, nil
}

// free reports with ErrExists that newName belongs to a project other than p,
// the one being renamed from old.
func free(ctx context.Context, tx *sql.Tx, refs []SessionRef, p *registered, old, newName string) error {
	other, err := find(ctx, tx, newName)
	if err != nil {
		return err
	}
	if other != nil {
		if p != nil && other.id == p.id {
			return nil
		}
		return ErrExists
	}
	if key(newName) == key(old) {
		return nil
	}
	// A project need not be registered: sessions can have it from their
	// working directory alone.
	resolver, err := Load(ctx, tx, "")
	if err != nil {
		return err
	}
	for _, ref := range refs {
		if name, derived := resolver.Effective(ref.ID, ref.Cwd); derived && key(name) == key(newName) {
			return ErrExists
		}
	}
	return nil
}

// Merge moves the sessions and aliases of the project from into the project
// into, whose name is returned. Either may be one that only comes from working
// directories.
func (s *Service) Merge(ctx context.Context, from, into string) (ProjectName, error) {
	var result ProjectName
	from, into = strings.TrimSpace(from), strings.TrimSpace(into)
	if from == "" || into == "" {
		return result, ErrNameEmpty
	}
	err := s.inTx(ctx, func(tx *sql.Tx) error {
		source, err := find(ctx, tx, from)
		if err != nil {
			return err
		}
		target, err := find(ctx, tx, into)
		if err != nil {
			return err
		}
		switch {
		case source != nil && target != nil && source.id == target.id:
			result.Name = target.name
			return nil
		case source == nil && target == nil && key(from) == key(into):
			result.Name = into
			return nil
		}
		if target == nil {
			name, err := CleanName(into)
			if err != nil {
				return err
			}
			if target, err = create(ctx, tx, name); err != nil {
				return err
			}
		}
		result.Name = target.name
		if source == nil {
			return addAlias(ctx, tx, from, target.id)
		}
		for _, query := range []string{
			"UPDATE session_meta SET project_id = ? WHERE project_id = ?",
			"UPDATE project_aliases SET project_id = ? WHERE project_id = ?",
		} {
			if _, err := tx.ExecContext(ctx, query, target.id, source.id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM projects WHERE id = ?", source.id); err != nil {
			return err
		}
		return addAlias(ctx, tx, source.name, target.id)
	})
	if err != nil {
		return ProjectName{}, err
	}
	return result, nil
}

// Delete removes the registered project with the name. The database returns its
// sessions to automatic and drops its aliases; tags and insights stay.
func (s *Service) Delete(ctx context.Context, name string) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM projects WHERE name_key = ?", key(name))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		err = ErrNotFound
	}
	return err
}

// find returns the registered project with the name, else the one with it as an
// alias, else nil.
func find(ctx context.Context, q Querier, name string) (*registered, error) {
	for _, query := range []string{
		"SELECT id, name FROM projects WHERE name_key = ?",
		"SELECT p.id, p.name FROM project_aliases a JOIN projects p ON p.id = a.project_id WHERE a.alias_key = ?",
	} {
		var p registered
		err := q.QueryRowContext(ctx, query, key(name)).Scan(&p.id, &p.name)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		return &p, nil
	}
	return nil, nil
}

// create registers a project under a clean name that find does not know.
func create(ctx context.Context, tx *sql.Tx, name string) (*registered, error) {
	res, err := tx.ExecContext(ctx, "INSERT INTO projects (name, name_key, created_at) VALUES (?, ?, ?)",
		name, key(name), time.Now().UnixMilli())
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	return &registered{id: id, name: name}, err
}

func addAlias(ctx context.Context, tx *sql.Tx, alias string, project int64) error {
	_, err := tx.ExecContext(ctx, "INSERT OR REPLACE INTO project_aliases (alias_key, alias, project_id) VALUES (?, ?, ?)",
		key(alias), alias, project)
	return err
}
