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

func (e env) wantRunning(file string, kinds ...string) {
	e.t.Helper()
	got, err := e.Running(file)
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
	e.wantRunning(file)

	summary := e.start(ctx, KindSummary)
	e.claude.wait("call", 1)
	r.want(t, progress(KindSummary, "running"))
	e.wantRunning(file, KindSummary)
	learnings := e.start(ctx, KindLearnings)
	e.claude.wait("call", 2)
	r.want(t, progress(KindLearnings, "running"))
	e.wantRunning(file, KindLearnings, KindSummary)
	e.wantRunning("p/" + other + ".jsonl")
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
	e.wantRunning(file)
	r.mu.Lock()
	slices.SortFunc(r.list, func(a, b InsightProgress) int { return strings.Compare(a.Kind, b.Kind) })
	r.mu.Unlock()
	r.want(t, progress(KindLearnings, "done"), progress(KindSummary, "done"))

	// A result is there once it is reported done.
	e.progress = func(p InsightProgress) {
		if p.State == StateDone {
			if got, err := e.Running(p.File); err != nil || len(got) != 0 {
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
	e.wantRunning(file)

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
	if err := e.Cancel(file, KindLearnings); err != nil {
		t.Error(err)
	}
	if err := e.Cancel("p/"+other+".jsonl", KindSummary); err != nil {
		t.Error(err)
	}
	e.wantRunning(file, KindSummary)

	if err := e.Cancel(file, KindSummary); err != nil {
		t.Fatal(err)
	}
	if err := ended(t, done); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
	e.wantRunning(file)
	r.want(t, progress(KindSummary, "running"), progress(KindSummary, "canceled"))
	if got := e.get(); len(got) != 0 {
		t.Errorf("stored = %+v", got)
	}
	// Nothing to cancel any more.
	if err := e.Cancel(file, KindSummary); err != nil {
		t.Error(err)
	}
	r.want(t)

	if err := e.Cancel(file, "other"); !errors.Is(err, ErrUnknownKind) {
		t.Error(err)
	}
	if err := e.Cancel("../x.jsonl", KindSummary); err == nil || err.Error() != "bad file" {
		t.Error(err)
	}
	if _, err := e.Running("../x.jsonl"); err == nil || err.Error() != "bad file" {
		t.Error(err)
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
	e.wantRunning(file)
	r.want(t, progress(KindSummary, "running"), progress(KindSummary, "canceled"))

	// It can be started again.
	t.Setenv("FAKE_CLAUDE_MODE", "")
	e.create(KindSummary)
	r.want(t, progress(KindSummary, "running"), progress(KindSummary, "done"))
}

func (e env) wantStatus(want ClaudeStatus) {
	e.t.Helper()
	got, err := e.Status(ctx)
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
	if _, err := e.Status(gone); !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	e.wantStatus(available) // nothing was kept of the abandoned check
	e.Close()
}
