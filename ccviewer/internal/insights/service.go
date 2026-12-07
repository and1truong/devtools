// Package insights asks Claude Code about a session — a summary, its learnings
// — and keeps the answers and what they suggest recording (spec 03,
// docs/plan/03-gap-decisions.md G6).
//
// Nothing is applied automatically: a suggestion changes a session only when
// the user says so.
package insights

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"ccviewer/internal/config"
	"ccviewer/internal/projects"
	"ccviewer/internal/sessions"
)

// The errors a page shows as they are (spec 03 section 8). Those about the file
// are the sessions'.
var (
	ErrUnknownKind  = errors.New("unknown kind")
	ErrBusy         = errors.New("already generating")
	ErrNoSuggestion = errors.New("no suggestion to update")
	ErrNoContent    = errors.New("nothing to summarize in this session")
	ErrEmptyAnswer  = errors.New("Claude Code CLI returned an empty answer")
	errClosed       = errors.New("the app is quitting")
)

// The states of a suggestion.
const (
	statePending   = "pending"
	stateApplied   = "applied"
	stateDismissed = "dismissed"
)

// Insight is a stored answer about a session (spec 03 section 8.1).
type Insight struct {
	Kind    string `json:"kind"`
	Content string `json:"content"`
	Model   string `json:"model,omitempty"`
	// SrcSize and SrcMod (ms) are those of the session file the insight was
	// made from; it is stale when the file's differ.
	SrcSize int64 `json:"srcSize"`
	SrcMod  int64 `json:"srcMod"`
	// CreatedAt is in Unix seconds.
	CreatedAt int64       `json:"createdAt"`
	Suggest   *Suggestion `json:"suggest,omitempty"`
	// SuggestState is "applied" or "dismissed", and absent while pending.
	SuggestState string `json:"suggestState,omitempty"`
}

// InsightList is what is stored about a session, and the kinds there are.
type InsightList struct {
	Insights []Insight `json:"insights"`
	Kinds    []string  `json:"kinds"`
}

// ApplyRequest names what to record of a suggestion, as the user left it. An
// empty part is not applied.
type ApplyRequest struct {
	File    string   `json:"file"`
	Title   string   `json:"title,omitempty"`
	Project string   `json:"project,omitempty"`
	Tags    []string `json:"tags,omitempty"`
}

// SuggestionState is the state of a suggestion after a change.
type SuggestionState struct {
	State string `json:"state"`
}

// Options is the part of the configuration insights depend on.
type Options struct {
	ClaudePath string
	Model      string
	Prompts    config.Prompts
}

// Service answers for the insights of the sessions.
type Service struct {
	db       *sql.DB
	sessions *sessions.Service
	projects *projects.Service
	prompts  config.Prompts
	runner   *runner

	// stopped is done once the service is closed.
	stopped context.Context
	stop    context.CancelFunc
	running sync.WaitGroup

	mu     sync.Mutex
	busy   map[generation]bool
	closed bool
}

// generation is what only one call at a time may make.
type generation struct{ session, kind string }

// New returns the service. It does no I/O.
func New(db *sql.DB, list *sessions.Service, names *projects.Service, o Options) *Service {
	stopped, stop := context.WithCancel(context.Background())
	return &Service{
		db:       db,
		sessions: list,
		projects: names,
		prompts:  o.Prompts,
		runner:   newRunner(o.ClaudePath, o.Model),
		stopped:  stopped,
		stop:     stop,
		busy:     map[generation]bool{},
	}
}

// Close cancels what is being generated and waits until the processes are gone.
// They would otherwise outlive the app.
func (s *Service) Close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.stop()
	s.running.Wait()
}

// Get returns the insights of the session.
func (s *Service) Get(ctx context.Context, file string) (InsightList, error) {
	id, err := s.sessions.ID(file)
	if err != nil {
		return InsightList{}, err
	}
	list, err := s.read(ctx, id, "")
	if err != nil {
		return InsightList{}, err
	}
	return InsightList{Insights: list, Kinds: kinds()}, nil
}

// Create has Claude Code make the insight of the kind, replacing the one there
// is. It takes up to 5 minutes; cancelling ctx stops it and stores nothing.
func (s *Service) Create(ctx context.Context, file, kind string) (Insight, error) {
	var none Insight
	// The checks are in the order of spec 03 section 8.2.
	instructions := instruction(s.prompts, kind)
	if instructions == "" {
		return none, ErrUnknownKind
	}
	id, err := s.sessions.ID(file)
	if err != nil {
		return none, err
	}
	release, err := s.begin(generation{id, kind})
	if err != nil {
		return none, err
	}
	defer release()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.stopped, cancel)()

	session, err := s.sessions.Open(ctx, file)
	if err != nil {
		return none, err
	}
	content := transcriptText(session.Main)
	if content == "" {
		return none, ErrNoContent
	}
	if kind == KindSummary {
		suggest, err := s.suggestInstruction(ctx)
		if err != nil {
			return none, err
		}
		instructions += "\n\n" + suggest
	}

	got, err := s.runner.run(ctx, prompt(instructions, content))
	if err != nil {
		return none, err
	}
	text := got.text
	var suggestion *Suggestion
	if kind == KindSummary {
		text, suggestion = splitSuggestion(text)
	}
	if text = strings.TrimSpace(text); text == "" {
		return none, ErrEmptyAnswer
	}

	made := Insight{
		Kind:      kind,
		Content:   text,
		Model:     got.model,
		SrcSize:   session.Size,
		SrcMod:    session.ModTime.UnixMilli(),
		CreatedAt: time.Now().Unix(),
		Suggest:   suggestion,
	}
	// A cancelled ctx fails the write: nothing is stored then.
	if err := s.save(ctx, id, made); err != nil {
		return none, err
	}
	if err := s.markKnown(context.WithoutCancel(ctx), made.Suggest); err != nil {
		return none, err
	}
	return made, nil
}

// begin takes the lock of a generation and returns what releases it.
func (s *Service) begin(g generation) (func(), error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, errClosed
	}
	if s.busy[g] {
		return nil, ErrBusy
	}
	s.busy[g] = true
	s.running.Add(1)
	return func() {
		s.mu.Lock()
		delete(s.busy, g)
		s.mu.Unlock()
		s.running.Done()
	}, nil
}

// suggestInstruction asks for a suggestion, naming the projects and tags there
// are.
func (s *Service) suggestInstruction(ctx context.Context) (string, error) {
	listed, err := s.projects.List(ctx) // the most used first
	if err != nil {
		return "", err
	}
	used, err := s.projects.Tags(ctx) // the most used first
	if err != nil {
		return "", err
	}
	names := make([]string, len(listed))
	for i, p := range listed {
		names[i] = p.Name
	}
	tags := make([]string, len(used))
	for i, t := range used {
		tags[i] = t.Name
	}
	return suggestInstruction(s.prompts, names, tags), nil
}

// save stores the insight over the one of its kind. A new suggestion is
// pending.
func (s *Service) save(ctx context.Context, id string, in Insight) error {
	var suggestion sql.NullString
	if in.Suggest != nil {
		data, err := json.Marshal(in.Suggest)
		if err != nil {
			return err
		}
		suggestion = sql.NullString{String: string(data), Valid: true}
	}
	_, err := s.db.ExecContext(ctx, `INSERT OR REPLACE INTO insights
		(session_id, kind, content, model, src_size, src_mod, created_at, suggest_json, suggest_state)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, in.Kind, in.Content, in.Model, in.SrcSize, in.SrcMod, in.CreatedAt, suggestion, statePending)
	return err
}

// read returns the insights of the session with the id, of one kind or, when
// kind is "", of all, ordered by kind. The result is never nil.
func (s *Service) read(ctx context.Context, id, kind string) ([]Insight, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT kind, content, model, src_size, src_mod, created_at, suggest_json, suggest_state
		FROM insights WHERE session_id = ? AND ? IN ('', kind) ORDER BY kind`, id, kind)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Insight{}
	for rows.Next() {
		var in Insight
		var suggestion sql.NullString
		var state string
		if err := rows.Scan(&in.Kind, &in.Content, &in.Model, &in.SrcSize, &in.SrcMod, &in.CreatedAt, &suggestion, &state); err != nil {
			return nil, err
		}
		if suggestion.String != "" {
			var stored Suggestion
			if err := json.Unmarshal([]byte(suggestion.String), &stored); err != nil {
				return nil, fmt.Errorf("stored suggestion: %w", err)
			}
			in.Suggest = &stored
			if state != statePending {
				in.SuggestState = state
			}
		}
		list = append(list, in)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close() // before markKnown, which may write the summary cache
	for _, in := range list {
		if err := s.markKnown(ctx, in.Suggest); err != nil {
			return nil, err
		}
	}
	return list, nil
}

// markKnown sets ProjectKnown on a suggestion that names a project. It scans
// the sessions, so it must not run inside a transaction.
func (s *Service) markKnown(ctx context.Context, suggestion *Suggestion) error {
	if suggestion == nil || suggestion.Project == "" {
		return nil
	}
	known, err := s.projects.Known(ctx, suggestion.Project)
	if err != nil {
		return err
	}
	suggestion.ProjectKnown = &known
	return nil
}

// Delete removes the insight of the kind, if there is one.
func (s *Service) Delete(ctx context.Context, file, kind string) error {
	id, err := s.sessions.ID(file)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, "DELETE FROM insights WHERE session_id = ? AND kind = ?", id, kind)
	return err
}

// ApplySuggestion records the title, project and tags of the request on the
// session and marks its suggestion applied: all of it, or on any error nothing
// (decision C8).
func (s *Service) ApplySuggestion(ctx context.Context, req ApplyRequest) (SuggestionState, error) {
	var none SuggestionState
	id, err := s.sessions.ID(req.File)
	if err != nil {
		return none, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return none, err
	}
	defer tx.Rollback()
	// First: without a suggestion nothing is to change.
	if err := setState(ctx, tx, id, stateApplied); err != nil {
		return none, err
	}
	if strings.TrimSpace(req.Title) != "" {
		if err := sessions.SetName(ctx, tx, id, req.Title); err != nil {
			return none, err
		}
	}
	if strings.TrimSpace(req.Project) != "" {
		if err := projects.AssignProject(ctx, tx, id, req.Project); err != nil {
			return none, err
		}
	}
	if len(req.Tags) > 0 {
		if err := projects.MergeTags(ctx, tx, id, req.Tags); err != nil {
			return none, err
		}
	}
	if err := tx.Commit(); err != nil {
		return none, err
	}
	return SuggestionState{State: stateApplied}, nil
}

// DismissSuggestion marks the suggestion of the session dismissed.
func (s *Service) DismissSuggestion(ctx context.Context, file string) (SuggestionState, error) {
	var none SuggestionState
	id, err := s.sessions.ID(file)
	if err != nil {
		return none, err
	}
	if err := setState(ctx, s.db, id, stateDismissed); err != nil {
		return none, err
	}
	return SuggestionState{State: stateDismissed}, nil
}

// setState sets the state of the suggestion the summary of a session carries.
func setState(ctx context.Context, db sessions.Execer, id, state string) error {
	res, err := db.ExecContext(ctx, `UPDATE insights SET suggest_state = ?
		WHERE session_id = ? AND kind = ? AND coalesce(suggest_json, '') <> ''`, state, id, KindSummary)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		err = ErrNoSuggestion
	}
	return err
}
