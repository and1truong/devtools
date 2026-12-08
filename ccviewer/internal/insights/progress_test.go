package insights

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// reports collects what a service reports of its generations.
type reports struct {
	mu   sync.Mutex
	list []InsightProgress
}

func (r *reports) take(p InsightProgress) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.list = append(r.list, p)
}

// want compares the reports since the last call.
func (r *reports) want(t *testing.T, want ...InsightProgress) {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	if !slices.Equal(r.list, want) {
		t.Errorf("reports = %+v, want %+v", r.list, want)
	}
	r.list = nil
}

func progressEnv(t *testing.T) (env, *reports) {
	t.Helper()
	e := newEnv(t)
	r := &reports{}
	e.progress = r.take
	return e, r
}

func (e env) wantRunning(session string, kinds ...string) {
	e.t.Helper()
	got, err := e.Running(session)
	if err != nil || got == nil || !slices.Equal(got, kinds) {
		e.t.Errorf("running = %#v, %v, want %v", got, err, kinds)
	}
}

// start runs Create beside the test and returns what receives its error.
func (e env) start(ctx context.Context, kind string) <-chan error {
	done := make(chan error, 1)
	go func() {
		_, err := e.Create(ctx, file, kind)
		done <- err
	}()
	return done
}

func ended(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(20 * time.Second):
		t.Fatal("the generation did not end")
		return nil
	}
}

func progress(kind, state string) InsightProgress {
	return InsightProgress{File: file, Kind: kind, State: state}
}

func TestRunningAndDone(t *testing.T) {
	e, r := progressEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "hold")
	e.wantRunning(id)

	summary := e.start(ctx, KindSummary)
	e.claude.wait("call", 1)
	r.want(t, progress(KindSummary, "running"))
	e.wantRunning(id, KindSummary)
	learnings := e.start(ctx, KindLearnings)
	e.claude.wait("call", 2)
	r.want(t, progress(KindLearnings, "running"))
	e.wantRunning(id, KindLearnings, KindSummary)
	e.wantRunning(other)
	// By session id, the kinds in the order of Get; none for the others.
	if got := e.RunningAll(); len(got) != 1 || !slices.Equal(got[id], []string{KindLearnings, KindSummary}) {
		t.Errorf("running all = %v", got)
	}
	// A refused call reports nothing.
	if _, err := e.Create(ctx, file, KindSummary); !errors.Is(err, ErrBusy) {
		t.Error(err)
	}
	r.want(t)

	write(t, filepath.Join(e.claude.record, "release"))
	for _, done := range []<-chan error{summary, learnings} {
		if err := ended(t, done); err != nil {
			t.Error(err)
		}
	}
	e.wantRunning(id)
	if got := e.RunningAll(); got == nil || len(got) != 0 {
		t.Errorf("running all = %#v", got)
	}
	r.mu.Lock()
	slices.SortFunc(r.list, func(a, b InsightProgress) int { return strings.Compare(a.Kind, b.Kind) })
	r.mu.Unlock()
	r.want(t, progress(KindLearnings, "done"), progress(KindSummary, "done"))

	// A result is there once it is reported done.
	e.progress = func(p InsightProgress) {
		if p.State == StateDone {
			if got, err := e.Running(id); err != nil || len(got) != 0 {
				t.Errorf("running at done: %v, %v", got, err)
			}
			if got := e.get(); len(got) != 2 {
				t.Errorf("stored at done: %+v", got)
			}
		}
	}
	e.create(KindSummary)
}

func TestFailureIsReported(t *testing.T) {
	e, r := progressEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "fail")
	t.Setenv("FAKE_CLAUDE_STDERR", "bad key sk-ant-"+"api03-notARealKey")
	if _, err := e.Create(ctx, file, KindSummary); err == nil {
		t.Fatal("no error")
	}
	r.want(t, progress(KindSummary, "running"), InsightProgress{File: file, Kind: KindSummary,
		State: "failed", Error: "Claude Code CLI failed: bad key ***"})
	e.wantRunning(id)

	// What is checked before the lock is held is not a generation.
	for _, c := range []struct{ file, kind string }{{file, "other"}, {"p/missing.jsonl", KindSummary}} {
		if _, err := e.Create(ctx, c.file, c.kind); err == nil {
			t.Fatal("no error")
		}
	}
	r.want(t)
}

func TestCancel(t *testing.T) {
	e, r := progressEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	done := e.start(ctx, KindSummary)
	e.claude.wait("pid", 1)

	// Cancelling something else leaves it running.
	if err := e.Cancel(id, KindLearnings); err != nil {
		t.Error(err)
	}
	if err := e.Cancel(other, KindSummary); err != nil {
		t.Error(err)
	}
	e.wantRunning(id, KindSummary)

	if err := e.Cancel(id, KindSummary); err != nil {
		t.Fatal(err)
	}
	if err := ended(t, done); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
	e.wantRunning(id)
	r.want(t, progress(KindSummary, "running"), progress(KindSummary, "canceled"))
	if got := e.get(); len(got) != 0 {
		t.Errorf("stored = %+v", got)
	}
	// Nothing to cancel any more.
	if err := e.Cancel(id, KindSummary); err != nil {
		t.Error(err)
	}
	r.want(t)

	if err := e.Cancel(id, "other"); !errors.Is(err, ErrUnknownKind) {
		t.Error(err)
	}
	// An id, not a file: nothing else is taken.
	for _, bad := range []string{"", file, "../x", "a.jsonl", strings.Repeat("a", 101)} {
		if err := e.Cancel(bad, KindSummary); err == nil || err.Error() != "bad id" {
			t.Errorf("cancel %q: %v", bad, err)
		}
		if _, err := e.Running(bad); err == nil || err.Error() != "bad id" {
			t.Errorf("running %q: %v", bad, err)
		}
	}
}

// As when the calling window is closed (decision C6).
func TestRunningAfterTheCallersContextEnded(t *testing.T) {
	e, r := progressEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	calling, closeWindow := context.WithCancel(ctx)
	defer closeWindow()
	done := e.start(calling, KindSummary)
	e.claude.wait("pid", 1)
	closeWindow()
	if err := ended(t, done); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
	e.wantRunning(id)
	r.want(t, progress(KindSummary, "running"), progress(KindSummary, "canceled"))

	// It can be started again.
	t.Setenv("FAKE_CLAUDE_MODE", "")
	e.create(KindSummary)
	r.want(t, progress(KindSummary, "running"), progress(KindSummary, "done"))
}

func (e env) wantStatus(want ClaudeStatus) {
	e.t.Helper()
	got, err := e.Status(ctx, false)
	if err != nil || got != want {
		e.t.Errorf("status = %+v, %v, want %+v", got, err, want)
	}
}

var (
	available = ClaudeStatus{ClaudeAvailable: true}
	notFound  = ClaudeStatus{Problem: "Claude Code CLI not found. Set claude_path in config.yaml."}
)

// withClaude makes the service look for claude at path.
func (e env) withClaude(path string) {
	e.runner.configured = path
}

func TestStatusIsCheckedOnce(t *testing.T) {
	e := newEnv(t)
	e.wantStatus(available)
	e.wantStatus(available)
	if help, calls := len(e.claude.recorded("help")), len(e.claude.calls()); help != 1 || calls != 0 {
		t.Errorf("--help ran %d times, %d prompts were sent", help, calls)
	}
}

func TestStatusIsCheckedAgainWhenARunFindsNoClaude(t *testing.T) {
	e := newEnv(t)
	moved := filepath.Join(e.dirs.Root, "claude")
	install := func() {
		if err := os.Symlink(e.claude.path, moved); err != nil {
			t.Fatal(err)
		}
	}
	e.withClaude(moved)
	e.wantStatus(notFound)

	// The answer is kept until a run says otherwise.
	install()
	e.wantStatus(notFound)
	e.create(KindSummary)
	e.wantStatus(available)

	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	e.wantStatus(available)
	if _, err := e.Create(ctx, file, KindSummary); !errors.Is(err, ErrNoClaude) {
		t.Fatal(err)
	}
	e.wantStatus(notFound)
}

func TestStatusOfAnUnsupportedVersion(t *testing.T) {
	e := newEnv(t)
	t.Setenv("FAKE_CLAUDE_OMIT", "--safe-mode")
	want := ClaudeStatus{Problem: "unsupported Claude Code version: missing --safe-mode"}
	e.wantStatus(want)
	e.wantStatus(want)
	if n := len(e.claude.recorded("help")); n != 1 {
		t.Errorf("--help ran %d times", n)
	}
}

func TestStatusOfAContextThatEnded(t *testing.T) {
	e := newEnv(t)
	gone, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := e.Status(gone, false); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	e.wantStatus(available) // nothing was kept of the abandoned check
	e.Close()
}

// The session is on no disk any more, and what runs for it can still be asked
// about and stopped.
func TestRunningAndCancelLookAtNoFile(t *testing.T) {
	e, r := progressEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	done := e.start(ctx, KindSummary)
	e.claude.wait("pid", 1)
	if err := os.Remove(filepath.Join(e.dirs.Sessions, file)); err != nil {
		t.Fatal(err)
	}
	e.wantRunning(id, KindSummary)
	if err := e.Cancel(id, KindSummary); err != nil {
		t.Fatal(err)
	}
	if err := ended(t, done); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
	r.want(t, progress(KindSummary, "running"), progress(KindSummary, "canceled"))
}

func TestTrashCancelsTheGenerationsOfTheSession(t *testing.T) {
	e, r := progressEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	summary := e.start(ctx, KindSummary)
	e.claude.wait("pid", 1)
	learnings := e.start(ctx, KindLearnings)
	e.claude.wait("pid", 2)
	elsewhere := make(chan error, 1)
	go func() {
		_, err := e.Create(ctx, "p/"+other+".jsonl", KindSummary)
		elsewhere <- err
	}()
	e.claude.wait("pid", 3)

	if err := e.list.Trash(ctx, file); err != nil {
		t.Fatal(err)
	}
	for _, done := range []<-chan error{summary, learnings} {
		if err := ended(t, done); !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v", err)
		}
	}
	e.wantRunning(id)
	e.wantRunning(other, KindSummary)
	for _, session := range []string{id, other} {
		got, err := e.read(ctx, session, "")
		if err != nil || len(got) != 0 {
			t.Errorf("stored = %+v, %v", got, err)
		}
	}
	r.mu.Lock()
	var canceled int
	for _, p := range r.list {
		if p.File == file && p.State == StateCanceled {
			canceled++
		}
	}
	r.mu.Unlock()
	if canceled != 2 {
		t.Errorf("reported canceled %d times", canceled)
	}

	if err := e.Cancel(other, KindSummary); err != nil {
		t.Fatal(err)
	}
	if err := ended(t, elsewhere); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
}

// A file that left while Claude was answering, by whatever means, gets nothing
// stored.
func TestNothingIsStoredForAFileThatLeft(t *testing.T) {
	e, r := progressEnv(t)
	t.Setenv("FAKE_CLAUDE_MODE", "hold")
	done := e.start(ctx, KindSummary)
	e.claude.wait("call", 1)
	if err := os.Rename(filepath.Join(e.dirs.Sessions, file), filepath.Join(e.dirs.Root, "gone.jsonl")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(e.claude.record, "release"))
	err := ended(t, done)
	if !errors.Is(err, ErrTrashed) || err.Error() != "session was moved to Trash" {
		t.Errorf("error = %v", err)
	}
	if got, err := e.read(ctx, id, ""); err != nil || len(got) != 0 {
		t.Errorf("stored = %+v, %v", got, err)
	}
	failed := progress(KindSummary, "failed")
	failed.Error = "session was moved to Trash"
	r.want(t, progress(KindSummary, "running"), failed)
}

// clock moves the time of the service only when told.
func (e env) clock() (pass func(time.Duration)) {
	now := time.Now()
	e.now = func() time.Time { return now }
	return func(d time.Duration) { now = now.Add(d) }
}

// That claude cannot be run is believed for 30 seconds only, so installing it
// needs no restart.
func TestStatusForgetsAProblemAfter30Seconds(t *testing.T) {
	e := newEnv(t)
	pass := e.clock()
	moved := filepath.Join(e.dirs.Root, "claude")
	e.withClaude(moved)
	e.wantStatus(notFound)
	if err := os.Symlink(e.claude.path, moved); err != nil {
		t.Fatal(err)
	}
	pass(problemKept - time.Nanosecond)
	e.wantStatus(notFound)
	pass(time.Nanosecond)
	e.wantStatus(available)

	// That it can be run is kept.
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	pass(time.Hour)
	e.wantStatus(available)
}

func TestStatusForgetsAnUnsupportedVersionAfter30Seconds(t *testing.T) {
	e := newEnv(t)
	pass := e.clock()
	t.Setenv("FAKE_CLAUDE_OMIT", "--safe-mode")
	want := ClaudeStatus{Problem: "unsupported Claude Code version: missing --safe-mode"}
	e.wantStatus(want)
	t.Setenv("FAKE_CLAUDE_OMIT", "") // updated
	e.wantStatus(want)
	pass(problemKept)
	e.wantStatus(available)
}

func TestStatusRecheck(t *testing.T) {
	e := newEnv(t)
	e.clock()
	moved := filepath.Join(e.dirs.Root, "claude")
	e.withClaude(moved)
	recheck := func(want ClaudeStatus) {
		t.Helper()
		if got, err := e.Status(ctx, true); err != nil || got != want {
			t.Errorf("status = %+v, %v, want %+v", got, err, want)
		}
	}
	e.wantStatus(notFound)
	if err := os.Symlink(e.claude.path, moved); err != nil {
		t.Fatal(err)
	}
	recheck(available)
	e.wantStatus(available) // and it is what is kept
	// The flags are asked about again too, as after another version was put in.
	t.Setenv("FAKE_CLAUDE_OMIT", "--safe-mode")
	e.wantStatus(available)
	recheck(ClaudeStatus{Problem: "unsupported Claude Code version: missing --safe-mode"})
}
