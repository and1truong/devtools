package sessions

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"ccviewer/internal/projects"
	"ccviewer/internal/transcript"
)

// ListResult is the session list.
type ListResult struct {
	// Sessions are ordered by last activity, the newest first.
	Sessions []Row `json:"sessions"`
	// Now is the time of the scan in Unix milliseconds.
	Now int64 `json:"now"`
}

// Row is one session of the list (docs/plan/03-gap-decisions.md G4).
type Row struct {
	// File is the path of the transcript relative to the sessions root, with
	// forward slashes; it addresses the session in the other calls.
	File string `json:"file"`
	ID   string `json:"id"`
	// Name is the one the user gave in this app, "" when none; Title comes
	// from the transcript.
	Name  string `json:"name"`
	Title string `json:"title"`
	Cwd   string `json:"cwd"`
	// Project is the effective project, "" for none: the assigned one, else
	// the one of the working directory. ProjectDerived marks a name that comes
	// from the directory with no project registered under it. ProjectKnown is
	// as in spec 03 section 8.1.
	Project        string   `json:"project"`
	ProjectDerived bool     `json:"projectDerived"`
	ProjectKnown   bool     `json:"projectKnown"`
	Tags           []string `json:"tags"`
	// Model is the most used one.
	Model string `json:"model"`
	// Msgs counts the user and the assistant messages.
	Msgs int `json:"msgs"`
	// Cost is in USD, sub-agents included; CostSub is the part of it that is
	// theirs. UnknownPrice marks a cost that is a lower bound.
	Cost         float64 `json:"cost"`
	CostSub      float64 `json:"costSub"`
	UnknownPrice bool    `json:"unknownPrice"`
	// Times are in Unix milliseconds; Started is 0 when unknown.
	Started    int64 `json:"started"`
	LastActive int64 `json:"lastActive"`
	FileMod    int64 `json:"fileMod"`
	Size       int64 `json:"size"`
	// Subagents is the number of sub-agents.
	Subagents int `json:"subagents"`
	// TLDR is that of the summary insight. SummaryStale reports a session file
	// that changed since the summary was made.
	TLDR              string `json:"tldr"`
	SummaryStale      bool   `json:"summaryStale"`
	HasSummary        bool   `json:"hasSummary"`
	SuggestionPending bool   `json:"suggestionPending"`
}

// candidate is a session file found by a scan, with the key its cached summary
// has to match.
type candidate struct {
	path string
	rel  string
	key  fileKey
}

// cached is a row of summary_cache.
type cached struct {
	key     fileKey
	version string
	json    string
}

// List scans the sessions root and returns a row per session. Only the files
// that changed since the last scan are parsed. A root that is missing or
// unreadable gives an empty list.
func (s *Service) List(ctx context.Context) (ListResult, error) {
	s.scanMu.Lock()
	defer s.scanMu.Unlock()
	result := ListResult{Sessions: []Row{}, Now: time.Now().UnixMilli()}

	found, err := s.scan(ctx)
	if err != nil {
		// The error is that of the context, or of reading the root.
		return result, ctx.Err()
	}
	summaries, err := s.summaries(ctx, found)
	if err != nil {
		return result, err
	}
	recorded, err := s.records(ctx, "")
	if err != nil {
		return result, err
	}
	for i, c := range found {
		sum := summaries[i]
		if sum == nil || strings.HasPrefix(sum.FirstPrompt, transcript.InsightMarker) {
			continue
		}
		result.Sessions = append(result.Sessions, recorded.row(c.rel, *sum))
	}
	slices.SortFunc(result.Sessions, func(a, b Row) int {
		return cmp.Or(cmp.Compare(b.LastActive, a.LastActive), cmp.Compare(a.File, b.File))
	})
	return result, nil
}

// scan returns the session files below the root, without following symbolic
// links. It fails when the root cannot be read; a directory further down that
// cannot be is left out.
func (s *Service) scan(ctx context.Context) ([]candidate, error) {
	root := s.root()
	var found []candidate
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if path == root {
			return err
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
		found = append(found, candidate{path: path, rel: filepath.ToSlash(rel), key: keyOf(path, info)})
		return nil
	})
	return found, err
}

// keyOf is the state of the session file at path, described by info, and of its
// sub-agent files.
func keyOf(path string, info fs.FileInfo) fileKey {
	return fileKey{size: info.Size(), mtime: info.ModTime().UnixNano(), sub: subagentFingerprint(path)}
}

// subagentFingerprint changes when a sub-agent file of the session is added,
// removed or changed. It is "" without a sub-agents directory.
func subagentFingerprint(path string) string {
	sessionDir := strings.TrimSuffix(path, suffix)
	dir := filepath.Join(sessionDir, "subagents")
	// As the parser: a linked directory is not read.
	for _, d := range []string{sessionDir, dir} {
		if info, err := os.Lstat(d); err != nil || !info.IsDir() {
			return ""
		}
	}
	files, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return "unreadable"
	}
	hash := sha256.New()
	for _, f := range files {
		if !strings.HasSuffix(f.Name(), suffix) || !f.Type().IsRegular() {
			continue
		}
		info, err := f.Info()
		if err != nil {
			continue
		}
		fmt.Fprintf(hash, "%q %d %d\n", f.Name(), info.Size(), info.ModTime().UnixNano())
	}
	return fmt.Sprintf("%x", hash.Sum(nil)[:8])
}

// summaries returns the summary of each candidate, nil for a file that cannot
// be read, from the cache where its key matches and by parsing otherwise. It
// brings the cache up to date.
func (s *Service) summaries(ctx context.Context, found []candidate) ([]*transcript.Summary, error) {
	cache, err := s.readCache(ctx)
	if err != nil {
		return nil, err
	}
	version := transcript.CacheVersion(s.prices)
	out := make([]*transcript.Summary, len(found))
	var misses []int
	for i, c := range found {
		if row, ok := cache[c.rel]; ok && row.key == c.key && row.version == version {
			var sum transcript.Summary
			if json.Unmarshal([]byte(row.json), &sum) == nil {
				out[i] = &sum
				continue
			}
		}
		misses = append(misses, i)
	}

	jobs := make(chan int)
	var workers sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(misses)) {
		workers.Go(func() {
			for i := range jobs {
				out[i] = summarize(found[i].path)
			}
		})
	}
	for _, i := range misses {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	workers.Wait()

	// What was parsed is kept even if the page gave up: the next scan needs it.
	if err := s.writeCache(context.WithoutCancel(ctx), found, misses, out, cache, version); err != nil {
		return nil, err
	}
	return out, ctx.Err()
}

// summarize parses one session, or returns nil. It runs on a worker, where a
// panic would end the app.
func summarize(path string) (sum *transcript.Summary) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("parsing %s: panic: %v", path, r)
			sum = nil
		}
	}()
	session, err := transcript.Load(path)
	if err != nil {
		log.Printf("reading a session: %v", err)
		return nil
	}
	s := session.Summary()
	return &s
}

func (s *Service) readCache(ctx context.Context) (map[string]cached, error) {
	cache := map[string]cached{}
	err := s.query(ctx, "SELECT rel_path, size, mtime_ns, sub_fp, cache_version, json FROM summary_cache", func(rows *sql.Rows) error {
		var rel string
		var c cached
		err := rows.Scan(&rel, &c.key.size, &c.key.mtime, &c.key.sub, &c.version, &c.json)
		cache[rel] = c
		return err
	})
	return cache, err
}

// writeCache stores what was parsed and removes the rows of files that are
// gone.
func (s *Service) writeCache(ctx context.Context, found []candidate, misses []int, summaries []*transcript.Summary, cache map[string]cached, version string) error {
	gone := map[string]bool{}
	for rel := range cache {
		gone[rel] = true
	}
	for _, c := range found {
		delete(gone, c.rel)
	}
	if len(misses) == 0 && len(gone) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, i := range misses {
		if summaries[i] == nil {
			continue
		}
		data, err := json.Marshal(summaries[i])
		if err != nil {
			return err
		}
		c := found[i]
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO summary_cache (rel_path, size, mtime_ns, sub_fp, cache_version, json)
			VALUES (?, ?, ?, ?, ?, ?)`, c.rel, c.key.size, c.key.mtime, c.key.sub, version, string(data)); err != nil {
			return err
		}
	}
	for rel := range gone {
		if _, err := tx.ExecContext(ctx, "DELETE FROM summary_cache WHERE rel_path = ?", rel); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// query calls scan for every row of the result.
func (s *Service) query(ctx context.Context, query string, scan func(*sql.Rows) error, args ...any) error {
	rows, err := s.db.QueryContext(ctx, query, args...)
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

// ProjectRefs returns what the projects of the listed sessions depend on, the
// last active first.
func (s *Service) ProjectRefs(ctx context.Context) ([]projects.SessionRef, error) {
	list, err := s.List(ctx)
	if err != nil {
		return nil, err
	}
	refs := make([]projects.SessionRef, len(list.Sessions))
	for i, row := range list.Sessions {
		refs[i] = projects.SessionRef{ID: row.ID, Cwd: row.Cwd}
	}
	return refs, nil
}

// records is what the database holds about sessions, by id.
type records struct {
	projects  *projects.Resolver
	names     map[string]string
	tags      map[string][]string
	summaries map[string]summaryRecord
}

type summaryRecord struct {
	content string
	srcSize int64
	srcMod  int64 // ms
	pending bool
}

// records reads what is recorded about the session with the id, or about all of
// them when id is "".
func (s *Service) records(ctx context.Context, id string) (records, error) {
	r := records{names: map[string]string{}, tags: map[string][]string{}, summaries: map[string]summaryRecord{}}
	one := sql.Named("id", id)
	var err error
	if r.projects, err = projects.Load(ctx, s.db, id); err != nil {
		return r, err
	}
	err = s.query(ctx, "SELECT id, name FROM session_meta WHERE :id IN ('', id)", func(rows *sql.Rows) error {
		var id, name string
		err := rows.Scan(&id, &name)
		r.names[id] = name
		return err
	}, one)
	if err != nil {
		return r, err
	}
	err = s.query(ctx, "SELECT session_id, tag FROM session_tags WHERE :id IN ('', session_id) ORDER BY tag", func(rows *sql.Rows) error {
		var id, tag string
		err := rows.Scan(&id, &tag)
		r.tags[id] = append(r.tags[id], tag)
		return err
	}, one)
	if err != nil {
		return r, err
	}
	err = s.query(ctx, `SELECT session_id, content, src_size, src_mod, coalesce(suggest_json, '') <> '' AND suggest_state = 'pending'
		FROM insights WHERE kind = 'summary' AND :id IN ('', session_id)`, func(rows *sql.Rows) error {
		var id string
		var rec summaryRecord
		err := rows.Scan(&id, &rec.content, &rec.srcSize, &rec.srcMod, &rec.pending)
		r.summaries[id] = rec
		return err
	}, one)
	return r, err
}

// row joins what the transcript says with what is recorded about the session.
func (r records) row(rel string, sum transcript.Summary) Row {
	row := Row{
		File:         rel,
		ID:           sum.ID,
		Name:         r.names[sum.ID],
		Title:        sum.Title,
		Cwd:          sum.Cwd,
		Tags:         r.tags[sum.ID],
		Model:        sum.Model,
		Msgs:         sum.Msgs,
		Cost:         sum.Cost,
		CostSub:      sum.CostSub,
		UnknownPrice: sum.UnknownPrice,
		Started:      sum.Started,
		LastActive:   sum.LastActive,
		FileMod:      sum.FileMod,
		Size:         sum.Size,
		Subagents:    sum.Subagents,
	}
	if row.Tags == nil {
		row.Tags = []string{}
	}
	row.Project, row.ProjectDerived = r.projects.Effective(sum.ID, sum.Cwd)
	// A session's project is registered or is the one derived from its
	// directory, so it is always a known one.
	row.ProjectKnown = row.Project != ""
	if rec, ok := r.summaries[sum.ID]; ok {
		row.HasSummary = true
		row.TLDR = tldr(rec.content)
		// Only a change of the session file makes a summary stale (spec 03
		// section 10).
		row.SummaryStale = rec.srcSize != sum.Size || rec.srcMod != sum.FileMod
		row.SuggestionPending = rec.pending
	}
	return row
}

// maxTLDRRunes bounds the TL;DR a row carries: the model chose its first line,
// which every row of the list holds (docs/plan/02-architecture.md section 4.1).
const maxTLDRRunes = 500

// tldr is the rest of the first line of an insight when that starts with
// "TL;DR:", else "" (spec 03 line 25), cut after maxTLDRRunes characters.
func tldr(content string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(content), "\n")
	rest, ok := strings.CutPrefix(strings.TrimSpace(line), "TL;DR:")
	if !ok {
		return ""
	}
	short, _ := clip(strings.TrimSpace(rest), maxTLDRRunes)
	return short
}
