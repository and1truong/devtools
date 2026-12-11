//go:build unix

package insights

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// gone waits until there is no process with the id.
func gone(t *testing.T, pid string) {
	t.Helper()
	n, err := strconv.Atoi(pid)
	if err != nil {
		t.Fatal(err)
	}
	for range 300 {
		if errors.Is(syscall.Kill(n, 0), syscall.ESRCH) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("process %d is still there", n)
	syscall.Kill(n, syscall.SIGKILL)
}

func TestCancelKillsTheProcessGroup(t *testing.T) {
	c, _ := fakeClaude(t)
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	r := testRunner(c.path)
	cancelled, cancel := context.WithCancel(ctx)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		_, err := r.run(cancelled, "x")
		done <- err
	}()
	child := c.wait("pid", 1)[0]
	started := time.Now()
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("cancelling took %v", took)
	}
	gone(t, child)
}

func TestTimeoutKillsTheProcessGroup(t *testing.T) {
	c, _ := fakeClaude(t)
	r := testRunner(c.path)
	if r.timeout != 5*time.Minute {
		t.Errorf("timeout = %v", r.timeout)
	}
	if _, err := r.run(ctx, "x"); err != nil { // so --help is not timed
		t.Fatal(err)
	}
	t.Setenv("FAKE_CLAUDE_MODE", "sleep")
	r.timeout = 3 * time.Second
	if _, err := r.run(ctx, "x"); !errors.Is(err, ErrTimeout) {
		t.Errorf("error = %v", err)
	}
	gone(t, c.wait("pid", 1)[0])
}

// script writes an executable shell script.
func script(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLocate(t *testing.T) {
	_, d := fakeClaude(t)
	exe := func(parts ...string) string {
		return script(t, filepath.Join(append([]string{d.Root}, parts...)...), "exit 0")
	}
	locate := func(r *runner) (string, string) {
		t.Helper()
		bin, env, err := r.locate(ctx)
		if err != nil {
			return "", err.Error()
		}
		path := ""
		for _, v := range env {
			if rest, ok := strings.CutPrefix(v, "PATH="); ok {
				path = rest
			}
		}
		return bin, path
	}
	withDirs := func(configured string) *runner {
		r := newRunner(configured, "haiku")
		r.systemDirs = []string{filepath.Join(d.Root, "system")}
		return r
	}

	if _, msg := locate(withDirs("")); msg != "Claude Code CLI not found. Set claude_path in config.yaml." {
		t.Errorf("nothing installed: %q", msg)
	}

	// The login shell: its profile prints things, and its PATH has claude.
	inShell := exe("shellbin", "claude")
	shellPath := filepath.Dir(inShell) + ":/usr/bin:/bin"
	t.Setenv("SHELL", script(t, filepath.Join(d.Root, "sh", "login"),
		"echo 'welcome from the profile'\nPATH='"+shellPath+"'\nexport PATH\neval \"$2\""))
	bin, path := locate(withDirs(""))
	if bin != inShell {
		t.Errorf("from the shell: %q, %q", bin, path)
	}
	if path != shellPath {
		t.Errorf("PATH = %q", path)
	}

	// The usual places come before it, the home directory first.
	system := exe("system", "claude")
	if bin, path := locate(withDirs("")); bin != system || !strings.HasPrefix(path, filepath.Dir(system)+":"+filepath.Dir(inShell)+":") {
		t.Errorf("system directory: %q, PATH %q", bin, path)
	}
	local := exe("home", ".claude", "local", "claude")
	if bin, _ := locate(withDirs("")); bin != local {
		t.Errorf("~/.claude/local: %q", bin)
	}
	user := exe("home", ".local", "bin", "claude")
	if bin, _ := locate(withDirs("")); bin != user {
		t.Errorf("~/.local/bin: %q", bin)
	}

	// A configured path wins, and nothing replaces one that is not there.
	configured := exe("mine", "claude-wrapper")
	if bin, _ := locate(withDirs(configured)); bin != configured {
		t.Errorf("configured: %q", bin)
	}
	if bin, msg := locate(withDirs(filepath.Join(d.Root, "missing"))); bin != "" || msg != ErrNoClaude.Error() {
		t.Errorf("configured and missing: %q, %q", bin, msg)
	}
}

func TestSlowLoginShellIsGivenUp(t *testing.T) {
	c, d := fakeClaude(t)
	t.Setenv("SHELL", script(t, filepath.Join(d.Root, "sh", "slow"), "/bin/sleep 60"))
	r := testRunner(c.path)
	if r.shellTimeout != 5*time.Second {
		t.Errorf("shell timeout = %v", r.shellTimeout)
	}
	r.shellTimeout = 200 * time.Millisecond
	started := time.Now()
	bin, env, err := r.locate(ctx)
	if err != nil || bin != c.path {
		t.Fatalf("%q, %v", bin, err)
	}
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("took %v", took)
	}
	// Without an answer the app's own PATH is used.
	if got := env[len(env)-1]; !strings.Contains(got, os.Getenv("PATH")) {
		t.Errorf("%q", got)
	}
}

// countedShell is a login shell that notes each time it is asked and then does
// body. asks returns how often that was.
func countedShell(t *testing.T, root, body string) (asks func() int) {
	t.Helper()
	noted := filepath.Join(root, "asks")
	t.Setenv("SHELL", script(t, filepath.Join(root, "sh", "counted"), "echo asked >> '"+noted+"'\n"+body))
	return func() int {
		data, err := os.ReadFile(noted)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Fatal(err)
		}
		return strings.Count(string(data), "\n")
	}
}

func TestSlowLoginShellIsAskedOnce(t *testing.T) {
	c, d := fakeClaude(t)
	asks := countedShell(t, d.Root, "exec /bin/sleep 60")
	r := testRunner(c.path)
	r.shellTimeout = time.Second
	for range 2 {
		if bin, _, err := r.locate(ctx); err != nil || bin != c.path {
			t.Fatalf("%q, %v", bin, err)
		}
	}
	if n := asks(); n != 1 {
		t.Errorf("the shell was asked %d times", n)
	}
}

// Without a claude, one more question may tell where it is, but only one.
func TestFailedLoginShellIsAskedAgainOnce(t *testing.T) {
	_, d := fakeClaude(t)
	asks := countedShell(t, d.Root, "exit 1")
	r := testRunner("")
	for i, want := range []int{1, 2, 2} {
		if _, _, err := r.locate(ctx); !errors.Is(err, ErrNoClaude) {
			t.Fatalf("lookup %d: %v", i+1, err)
		}
		if n := asks(); n != want {
			t.Errorf("after lookup %d the shell was asked %d times, want %d", i+1, n, want)
		}
	}

	// A configured path does not come from the shell: asking again is no help.
	r = testRunner(filepath.Join(d.Root, "missing"))
	before := asks()
	for range 3 {
		if _, _, err := r.locate(ctx); !errors.Is(err, ErrNoClaude) {
			t.Fatal(err)
		}
	}
	if n := asks() - before; n != 1 {
		t.Errorf("with a configured path the shell was asked %d times", n)
	}
}

func TestLoginShellAnswersTheSecondTime(t *testing.T) {
	_, d := fakeClaude(t)
	inShell := script(t, filepath.Join(d.Root, "shellbin", "claude"), "exit 0")
	first := filepath.Join(d.Root, "first")
	asks := countedShell(t, d.Root, "if [ ! -e '"+first+"' ]; then : > '"+first+"'; exit 1; fi\n"+
		"PATH='"+filepath.Dir(inShell)+"'\neval \"$2\"")
	r := testRunner("")
	if _, _, err := r.locate(ctx); !errors.Is(err, ErrNoClaude) {
		t.Fatal(err)
	}
	for range 2 {
		if bin, _, err := r.locate(ctx); err != nil || bin != inShell {
			t.Fatalf("%q, %v", bin, err)
		}
	}
	if n := asks(); n != 2 {
		t.Errorf("the shell was asked %d times", n)
	}
}

// A run waiting for the shell can be cancelled and holds nothing else up, and a
// cancelled question is not taken for the shell's answer.
func TestCancelWhileTheLoginShellIsAsked(t *testing.T) {
	c, d := fakeClaude(t)
	asks := countedShell(t, d.Root, "exec /bin/sleep 60")
	r := testRunner(c.path)
	r.shellTimeout = 30 * time.Second
	asking, cancelAsking := context.WithCancel(ctx)
	defer cancelAsking()
	asked := make(chan struct{})
	go func() {
		defer close(asked)
		r.locate(asking)
	}()
	for range 1000 {
		if asks() == 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	started := time.Now()
	if !r.mu.TryLock() {
		t.Error("the lock of the flag checks is held while the shell is asked")
	} else {
		r.mu.Unlock()
	}
	waiting, cancelWaiting := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancelWaiting()
	r.locate(waiting)
	if took := time.Since(started); took > 10*time.Second {
		t.Errorf("the waiting run was held for %v", took)
	}

	cancelAsking()
	<-asked
	r.shellTimeout = time.Second
	r.locate(ctx)
	r.locate(ctx)
	if n := asks(); n != 2 {
		t.Errorf("the shell was asked %d times", n)
	}
}

// Status asks the login shell at most the first time: the second question is a
// run's. Until a run has asked it, a claude only the shell knows is not ruled
// out.
func TestStatusLeavesTheSecondQuestionToARun(t *testing.T) {
	e := newEnv(t)
	asks := countedShell(t, e.dirs.Root, "exit 1")
	e.withClaude("")
	for range 2 {
		e.wantStatus(available)
	}
	if n := asks(); n != 1 {
		t.Errorf("after Status the shell was asked %d times", n)
	}
	if _, err := e.Create(ctx, file, KindSummary); !errors.Is(err, ErrNoClaude) {
		t.Fatal(err)
	}
	if n := asks(); n != 2 {
		t.Errorf("after a run the shell was asked %d times", n)
	}
	e.wantStatus(notFound)
	if n := asks(); n != 2 {
		t.Errorf("the shell was asked %d times", n)
	}
}

// Close does not leave a flag check behind.
func TestCloseStopsAStatusCheck(t *testing.T) {
	e := newEnv(t)
	started := filepath.Join(e.dirs.Root, "started")
	e.withClaude(script(t, filepath.Join(e.dirs.Root, "hanging", "claude"), ": > '"+started+"'\nexec /bin/sleep 60"))
	done := make(chan error, 1)
	go func() {
		_, err := e.Status(ctx, false)
		done <- err
	}()
	for range 1000 {
		if _, err := os.Stat(started); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.Close()
	if err := ended(t, done); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v", err)
	}
	if _, err := e.Status(ctx, false); err == nil {
		t.Error("a closed service checked")
	}
}

// A claude installed where only the login shell knows of it is found without a
// restart: after 30 seconds, or at once when asked to look again. A shell that
// never answers is waited for again only when asked to.
func TestStatusAsksTheLoginShellAgain(t *testing.T) {
	e := newEnv(t)
	pass := e.clock()
	e.withClaude("")
	dir := filepath.Join(e.dirs.Root, "shellbin")
	asks := countedShell(t, e.dirs.Root, "PATH='"+dir+"'\neval \"$2\"")
	want := func(status ClaudeStatus, recheck bool, asked int) {
		t.Helper()
		if got, err := e.Status(ctx, recheck); err != nil || got != status {
			t.Errorf("status = %+v, %v, want %+v", got, err, status)
		}
		if n := asks(); n != asked {
			t.Errorf("the shell was asked %d times, want %d", n, asked)
		}
	}
	install := func() {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(e.claude.path, filepath.Join(dir, "claude")); err != nil {
			t.Fatal(err)
		}
	}
	uninstall := func() {
		if err := os.Remove(filepath.Join(dir, "claude")); err != nil {
			t.Fatal(err)
		}
	}

	want(notFound, false, 1)
	install()
	want(notFound, false, 1)
	pass(problemKept)
	want(available, false, 2)
	uninstall()
	want(notFound, true, 3)
	install()
	want(available, true, 4)
}

func TestStatusDoesNotWaitForASilentShellAgain(t *testing.T) {
	e := newEnv(t)
	pass := e.clock()
	e.withClaude("")
	asks := countedShell(t, e.dirs.Root, "exit 1")
	if _, err := e.Create(ctx, file, KindSummary); !errors.Is(err, ErrNoClaude) {
		t.Fatal(err)
	}
	if _, err := e.Create(ctx, file, KindSummary); !errors.Is(err, ErrNoClaude) {
		t.Fatal(err)
	}
	before := asks()
	e.wantStatus(notFound)
	pass(problemKept)
	// The shell was asked twice and said nothing: that still holds.
	e.wantStatus(notFound)
	if n := asks(); n != before {
		t.Errorf("an expired answer asked the silent shell again: %d times, was %d", n, before)
	}
	if _, err := e.Status(ctx, true); err != nil {
		t.Fatal(err)
	}
	if n := asks(); n != before+1 {
		t.Errorf("a recheck asked the shell %d times, want %d", n, before+1)
	}
}
