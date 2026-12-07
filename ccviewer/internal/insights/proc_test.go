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
