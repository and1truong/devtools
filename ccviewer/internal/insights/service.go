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
	"ccviewer/internal/redact"
	"ccviewer/internal/sessions"
	"ccviewer/internal/transcript"
)

// The errors a page shows as they are (spec 03 section 8). Those about the file
// are the sessions'.
var (
	ErrUnknownKind  = errors.New("unknown kind")
	ErrBusy         = errors.New("already generating")
	ErrNoSuggestion = errors.New("no suggestion to update")
	ErrNoContent    = errors.New("nothing to summarize in this session")
	ErrEmptyAnswer  = errors.New("Claude Code CLI returned an empty answer")
	ErrTrashed      = errors.New("session was moved to Trash")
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
	// Progress, when set, is told of every generation that starts and ends, one
	// call at a time and in that order. It must not block or start another.
	Progress func(InsightProgress)
}

// The states a generation goes through: running, then one of the others.
const (
	StateRunning  = "running"
	StateDone     = "done"
	StateFailed   = "failed"
	StateCanceled = "canceled"
)

// InsightProgress is a change of state of a generation. File is the one Create
// was given; Error says why a generation failed.
type InsightProgress struct {
	File  string `json:"file"`
	Kind  string `json:"kind"`
	State string `json:"state"`
	Error string `json:"error,omitempty"`
}

// ClaudeStatus says whether insights can be generated. Problem is why not.
type ClaudeStatus struct {
	ClaudeAvailable bool   `json:"claudeAvailable"`
	Problem         string `json:"problem"`
}

// statusTimeout bounds looking for claude and asking it for its flags.
const statusTimeout = 30 * time.Second

// problemKept is how long Status goes on saying that claude cannot be run, so
// that installing or updating it needs no restart.
const problemKept = 30 * time.Second

// Service answers for the insights of the sessions.
type Service struct {
	db       *sql.DB
	sessions *sessions.Service
	projects *projects.Service
	prompts  config.Prompts
	runner   *runner
	progress func(InsightProgress)

	// stopped is done once the service is closed.
	stopped context.Context
	stop    context.CancelFunc
	running sync.WaitGroup

	// reporting is held while a generation starts or ends and that is reported,
	// so that the reports are in the order of what happened. It is taken before
	// mu.
	reporting sync.Mutex

	mu sync.Mutex
	// busy holds what cancels each generation under way.
	busy   map[generation]context.CancelFunc
	closed bool
	// status is the cached answer of Status, nil when it has to be found out,
	// and statusAt when it was kept. runs counts what has since said something
	// about it: runs of claude, and requests to look again.
	status   *ClaudeStatus
	statusAt time.Time
	runs     int
	// now is replaced by tests.
	now func() time.Time
}

// generation is what only one call at a time may make.
type generation struct{ session, kind string }

// New returns the service, which cancels what it generates for a session that
// list moves to the Trash. It does no I/O.
func New(db *sql.DB, list *sessions.Service, names *projects.Service, o Options) *Service {
	stopped, stop := context.WithCancel(context.Background())
	s := &Service{
		db:       db,
		sessions: list,
		projects: names,
		prompts:  o.Prompts,
		runner:   newRunner(o.ClaudePath, o.Model),
		progress: o.Progress,
		stopped:  stopped,
		stop:     stop,
		busy:     map[generation]context.CancelFunc{},
		now:      time.Now,
	}
	list.BeforeTrash(s.cancelSession)
	return s
}

// cancelSession stops whatever is being generated for the session.
func (s *Service) cancelSession(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for g, cancel := range s.busy {
		if g.session == id {
			cancel()
		}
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
// is. It takes up to 5 minutes; cancelling ctx, Cancel, or moving the session to
// the Trash stops it and stores nothing.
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
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.stopped, cancel)()
	finish, err := s.begin(generation{id, kind}, file, cancel)
	if err != nil {
		return none, err
	}
	// What is reported should generate panic.
	failure := errors.New("the generation was interrupted")
	defer func() { finish(ctx, failure) }()

	made, err := s.generate(ctx, id, file, kind, instructions)
	failure = err
	return made, err
}

// generate is Create once it holds the lock.
func (s *Service) generate(ctx context.Context, id, file, kind, instructions string) (Insight, error) {
	var none Insight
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
	s.noteRun(err)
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
	// The file may have left while Claude was answering, or have been moved by
	// a Trash that began before this generation did. Nothing is kept of it then.
	if _, err := s.sessions.ID(file); err != nil {
		if errors.Is(err, sessions.ErrNotFound) {
			return none, ErrTrashed
		}
		return none, err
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

// begin takes the lock of a generation, which cancel stops, and reports it as
// running. finish releases the lock and reports how it ended: with the context
// it ran under and its error.
func (s *Service) begin(g generation, file string, cancel context.CancelFunc) (finish func(context.Context, error), err error) {
	s.reporting.Lock()
	defer s.reporting.Unlock()
	s.mu.Lock()
	switch {
	case s.closed:
		err = errClosed
	case s.busy[g] != nil:
		err = ErrBusy
	default:
		s.busy[g] = cancel
		s.running.Add(1)
	}
	s.mu.Unlock()
	if err != nil {
		return nil, err
	}
	s.report(InsightProgress{File: file, Kind: g.kind, State: StateRunning})
	return func(ctx context.Context, failure error) {
		defer s.running.Done()
		s.reporting.Lock()
		defer s.reporting.Unlock()
		s.mu.Lock()
		delete(s.busy, g)
		s.mu.Unlock()
		p := InsightProgress{File: file, Kind: g.kind, State: StateDone}
		switch {
		case failure == nil:
		case ctx.Err() != nil:
			p.State = StateCanceled
		default:
			p.State, p.Error = StateFailed, redact.String(failure.Error())
		}
		s.report(p)
	}, nil
}

func (s *Service) report(p InsightProgress) {
	if s.progress != nil {
		s.progress(p)
	}
}

// Running returns the kinds being generated for the session with the id, in the
// order of Get. The result is never nil. No file is looked at: a session that
// has left may still have a generation ending.
func (s *Service) Running(id string) ([]string, error) {
	if !transcript.ValidID(id) {
		return nil, sessions.ErrBadID
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	running := []string{}
	for _, kind := range kinds() {
		if s.busy[generation{id, kind}] != nil {
			running = append(running, kind)
		}
	}
	return running, nil
}

// RunningAll returns the kinds being generated for every session that has any,
// by session id, in the order of Get. The result is never nil.
func (s *Service) RunningAll() map[string][]string {
	s.mu.Lock()
	defer s.mu.Unlock()
	running := map[string][]string{}
	for _, kind := range kinds() {
		for g := range s.busy {
			if g.kind == kind {
				running[g.session] = append(running[g.session], kind)
			}
		}
	}
	return running
}

// Cancel stops the generation of the kind for the session with the id, which
// then stores nothing and is reported as canceled. When none is under way, as
// when it has just ended, there is nothing to do. No file is looked at.
func (s *Service) Cancel(id, kind string) error {
	if instruction(s.prompts, kind) == "" {
		return ErrUnknownKind
	}
	if !transcript.ValidID(id) {
		return sessions.ErrBadID
	}
	s.mu.Lock()
	cancel := s.busy[generation{id, kind}]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	return nil
}

// Status reports whether claude can be run, without running a prompt. That it
// can is kept until a run says otherwise; that it cannot, for 30 seconds. With
// recheck it is looked for afresh, the login shell asked again. Finding it out
// may take seconds (the login shell is asked), so nothing a page needs in order
// to show should wait for it.
func (s *Service) Status(ctx context.Context, recheck bool) (ClaudeStatus, error) {
	var none ClaudeStatus
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return none, errClosed
	}
	problem := s.status != nil && !s.status.ClaudeAvailable
	expired := problem && s.now().Sub(s.statusAt) >= problemKept
	if s.status != nil && !recheck && !expired {
		defer s.mu.Unlock()
		return *s.status, nil
	}
	if recheck {
		s.runs++ // a check already under way is not to be kept over this one
	}
	s.status = nil
	runs := s.runs
	s.running.Add(1) // Close waits for what is asked of claude
	s.mu.Unlock()
	defer s.running.Done()

	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(s.stopped, cancel)()
	limited, done := context.WithTimeout(ctx, statusTimeout)
	defer done()
	if recheck || expired {
		// A shell that did not answer is only waited for again when the user
		// asks.
		s.runner.forget(limited, recheck)
	}
	err := s.runner.check(limited)
	if ctx.Err() != nil {
		return none, ctx.Err()
	}
	got := ClaudeStatus{ClaudeAvailable: true}
	// Only an answer that would be the same next time is kept.
	keep := err == nil
	switch {
	case err == nil:
	case errors.Is(err, errUndecided):
		// Not disabled: a run is what asks the shell again.
	default:
		got = ClaudeStatus{Problem: redact.String(err.Error())}
		keep = errors.Is(err, ErrNoClaude) || errors.Is(err, errUnsupported)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// A run that ended meanwhile knows better.
	if keep && limited.Err() == nil && s.runs == runs {
		s.status, s.statusAt = &got, s.now()
	}
	return got, nil
}

// noteRun brings the cached status in line with how a run ended.
func (s *Service) noteRun(err error) {
	var status *ClaudeStatus
	switch {
	case err == nil:
		status = &ClaudeStatus{ClaudeAvailable: true}
	case errors.Is(err, ErrNoClaude), errors.Is(err, errUnsupported):
		// Status finds out again.
	default:
		return // nothing about whether claude can be run
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status = status
	s.runs++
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
