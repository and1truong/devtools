//go:build e2e && darwin

// Package e2e tests the app in the real webview. It builds the app with the tag
// e2e, runs it with every data location in a temporary directory and drives it
// over the Unix socket of MyGo's automation plugin
// (docs/plan/04-security.md section 4).
package e2e

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Limits. The app is killed after appLifetime, or the limit startFor is given,
// or shortly before the test's own deadline if that comes first, whatever the
// test is doing: a hung test leaves no window.
const (
	buildTimeout = 3 * time.Minute
	appLifetime  = 3 * time.Minute
	callTimeout  = 20 * time.Second
)

// dataVars are the data locations a run must set, each in a temporary
// directory.
var dataVars = []string{
	"CCV_DATA_DIR", "CC_SESSIONS_DIR", "CC_TRASH_DIR",
	"CC_ARTIFACTS_DIR", "CC_VIEWER_DB", "CCV_CONFIG",
}

// checkEnv refuses an environment in which the app could touch the user's own
// data (docs/plan/04-security.md section 3).
func checkEnv(env []string, home string) error {
	values := map[string]string{}
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		values[key] = value
	}
	support := filepath.Join(home, "Library", "Application Support")
	real := []string{
		filepath.Join(home, ".claude"),
		filepath.Join(home, ".Trash"),
		filepath.Join(support, "CC Viewer"),
		filepath.Join(support, "local.devtools.ccviewer"),
	}
	// The file system ignores case.
	within := func(path, dir string) bool {
		path, dir = strings.ToLower(path), strings.ToLower(dir)
		return path == dir || strings.HasPrefix(path, strings.TrimSuffix(dir, "/")+"/")
	}
	for _, name := range dataVars {
		path := values[name]
		if !filepath.IsAbs(path) {
			return fmt.Errorf("unsafe environment: %s is unset or relative", name)
		}
		for _, p := range []string{filepath.Clean(path), resolved(path)} {
			for _, r := range real {
				// Inside the real data, or holding it.
				if within(p, r) || within(r, p) || within(p, resolved(r)) {
					return fmt.Errorf("unsafe environment: %s=%s overlaps %s", name, path, r)
				}
			}
		}
	}
	return nil
}

// resolved follows the symlinks of as much of path as exists.
func resolved(path string) string {
	path = filepath.Clean(path)
	rest := ""
	for dir := path; ; dir = filepath.Dir(dir) {
		if real, err := filepath.EvalSymlinks(dir); err == nil {
			return filepath.Join(real, rest)
		}
		if dir == filepath.Dir(dir) {
			return path
		}
		rest = filepath.Join(filepath.Base(dir), rest)
	}
}

// App is a running e2e build of the app. Every path is under Root.
type App struct {
	Root      string
	Data      string // CCV_DATA_DIR: the logs of the test build are here
	Artifacts string // CC_ARTIFACTS_DIR, inside Data as by default
	Socket    string

	t *testing.T
	// lifetime is how long the app may run at most.
	lifetime time.Duration
	cmd      *exec.Cmd
	exited   chan struct{}
	conn     net.Conn
	lines    *bufio.Reader
	request  int
}

// Window is a window of the app, as the automation plugin lists it.
type Window struct {
	ID    int    `json:"id"`
	Title string `json:"title"` // of the native window
	Kind  string `json:"kind"`
	URL   string `json:"url"`
}

// Start builds the app, has seed put into the run's data what must be there
// before the app starts, and runs it. The app is stopped when the test ends; the
// directory of the run is removed, or kept for a look if the test failed.
func Start(t *testing.T, seed func(*App)) *App {
	t.Helper()
	return startFor(t, appLifetime, seed)
}

// startFor is Start with another limit on how long the app runs, for a run that
// takes longer.
func startFor(t *testing.T, lifetime time.Duration, seed func(*App)) *App {
	t.Helper()
	// Not t.TempDir: a socket path holds about 100 bytes.
	root, err := os.MkdirTemp("", "ccv-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	a := &App{
		Root:      root,
		Data:      filepath.Join(root, "data"),
		Artifacts: filepath.Join(root, "data", "artifacts"),
		Socket:    filepath.Join(root, "app.sock"),
		t:         t,
		lifetime:  lifetime,
	}
	t.Cleanup(a.cleanup)

	sessions, trash := filepath.Join(root, "sessions"), filepath.Join(root, "trash")
	for _, dir := range []string{a.Data, sessions, trash} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// Only what the app needs: nothing of the caller's CC_*, CCV_* or MYGO_*,
	// and none of its keys.
	env := []string{
		"CCV_DATA_DIR=" + a.Data,
		"CC_SESSIONS_DIR=" + sessions,
		"CC_TRASH_DIR=" + trash,
		"CC_ARTIFACTS_DIR=" + a.Artifacts,
		"CC_VIEWER_DB=" + filepath.Join(a.Data, "ccviewer.sqlite"),
		"CCV_CONFIG=" + filepath.Join(a.Data, "config.yaml"),
		"CCV_CLAUDE_PATH=" + filepath.Join(root, "no-claude"),
		"MYGO_AUTOMATION=" + a.Socket,
		"PATH=/usr/bin:/bin:/usr/sbin:/sbin",
	}
	for _, name := range []string{"HOME", "USER", "LOGNAME", "TMPDIR", "LANG"} {
		if value, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+value)
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	if err := checkEnv(env, home); err != nil {
		t.Fatal(err)
	}

	binary := a.build()
	seed(a)
	a.launch(binary, env)
	a.connect()
	return a
}

// build makes the app with the Makefile's sandbox build: tag e2e, inspector
// kept, and the data locations of the generate mode guarded.
func (a *App) build() string {
	a.t.Helper()
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		a.t.Fatal(err)
	}
	cmd := exec.Command("make", "-C", repo, "--no-print-directory", "sandbox-app", "SANDBOX="+a.Root)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		a.t.Fatal(err)
	}
	timer := time.AfterFunc(buildTimeout, func() { syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) })
	defer timer.Stop()
	if err := cmd.Wait(); err != nil {
		a.t.Fatalf("building the app: %v\n%s", err, out.String())
	}
	binaries, err := filepath.Glob(filepath.Join(a.Root, "build", "*", "*.app", "Contents", "MacOS", "*"))
	if err != nil || len(binaries) == 0 {
		binaries, err = filepath.Glob(filepath.Join(a.Root, "build", "*.app", "Contents", "MacOS", "*"))
	}
	if err != nil || len(binaries) != 1 {
		a.t.Fatalf("no single app binary was built: %v %v\n%s", binaries, err, out.String())
	}
	return binaries[0]
}

func (a *App) launch(binary string, env []string) {
	a.t.Helper()
	logFile, err := os.Create(filepath.Join(a.Root, "app.log"))
	if err != nil {
		a.t.Fatal(err)
	}
	defer logFile.Close() // the child has its own descriptor
	a.cmd = exec.Command(binary)
	a.cmd.Env, a.cmd.Dir = env, a.Root
	// In the test's process group, so that an interrupt ends both.
	a.cmd.Stdout, a.cmd.Stderr = logFile, logFile
	if err := a.cmd.Start(); err != nil {
		a.cmd = nil
		a.t.Fatal(err)
	}
	a.exited = make(chan struct{})
	cmd, exited := a.cmd, a.exited
	go func() {
		cmd.Wait()
		close(exited)
	}()
	lifetime := a.lifetime
	if deadline, ok := a.t.Deadline(); ok {
		lifetime = min(lifetime, time.Until(deadline)-15*time.Second)
	}
	go func() {
		select {
		case <-exited:
		case <-time.After(lifetime):
			cmd.Process.Kill()
		}
	}()
}

// PID is the process of the app.
func (a *App) PID() int { return a.cmd.Process.Pid }

func (a *App) connect() {
	a.t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for {
		conn, err := net.Dial("unix", a.Socket)
		if err == nil {
			a.conn, a.lines = conn, bufio.NewReader(conn)
			return
		}
		select {
		case <-a.exited:
			a.t.Fatal("the app exited before it could be driven")
		default:
		}
		if time.Now().After(deadline) {
			a.t.Fatalf("no automation socket: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// call sends one request of the automation protocol, a line of JSON, and
// decodes the result of the answer into out.
func (a *App) call(method string, params, out any) error {
	a.request++
	line, err := json.Marshal(map[string]any{"id": a.request, "method": method, "params": params})
	if err != nil {
		return err
	}
	if err := a.conn.SetDeadline(time.Now().Add(callTimeout)); err != nil {
		return err
	}
	if _, err := a.conn.Write(append(line, '\n')); err != nil {
		return err
	}
	for {
		answer, err := a.lines.ReadBytes('\n')
		if err != nil {
			return err
		}
		var response struct {
			ID     int             `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Code    string `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal(answer, &response); err != nil {
			return err
		}
		if response.ID != a.request {
			continue // the late answer to a request given up
		}
		if response.Error != nil {
			return fmt.Errorf("%s: %s: %s", method, response.Error.Code, response.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(response.Result, out)
	}
}

// Windows lists the windows of the app.
func (a *App) Windows() ([]Window, error) {
	var result struct {
		Windows []Window `json:"windows"`
	}
	err := a.call("windows", map[string]any{}, &result)
	return result.Windows, err
}

// Eval runs an expression in the main frame of a window, once, and decodes its
// value, a promise awaited, into out. It fails while the page navigates: Wait
// retries.
func (a *App) Eval(window int, script string, out any) error {
	var result struct {
		Value json.RawMessage `json:"value"`
	}
	if err := a.call("eval", map[string]any{"window": window, "script": script}, &result); err != nil {
		return err
	}
	if out == nil || len(result.Value) == 0 {
		return nil
	}
	return json.Unmarshal(result.Value, out)
}

// Wait evaluates a condition, which has no side effect, until it is true. Errors,
// as of a page that is navigating, are retried.
func (a *App) Wait(window int, condition string, timeout time.Duration) error {
	var last error
	ok := Poll(timeout, func() bool {
		var value bool
		last = a.Eval(window, condition, &value)
		return last == nil && value
	})
	if !ok {
		return fmt.Errorf("not true after %v: %s (last error: %v)", timeout, condition, last)
	}
	return nil
}

// Poll calls done until it returns true or the time is up.
func Poll(timeout time.Duration, done func() bool) bool {
	deadline := time.Now().Add(timeout)
	for {
		if done() {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Lines reads a log of the test build, one JSON value per line. A log not
// written yet is empty.
func Lines[T any](a *App, name string) []T {
	a.t.Helper()
	data, err := os.ReadFile(filepath.Join(a.Data, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		a.t.Fatal(err)
	}
	var out []T
	lines := strings.Split(string(data), "\n")
	// The part after the last newline is empty, or still being written.
	for _, line := range lines[:len(lines)-1] {
		var value T
		if err := json.Unmarshal([]byte(line), &value); err != nil {
			a.t.Fatalf("%s: %v: %q", name, err, line)
		}
		out = append(out, value)
	}
	return out
}

// Stop ends the app. It does not ask the app to close its window.
func (a *App) Stop() {
	if a.conn != nil {
		a.conn.Close()
		a.conn = nil
	}
	if a.cmd == nil {
		return
	}
	a.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-a.exited:
	case <-time.After(5 * time.Second):
		a.cmd.Process.Kill()
		select {
		case <-a.exited:
		case <-time.After(5 * time.Second):
			a.t.Errorf("the app, process %d, did not exit", a.cmd.Process.Pid)
		}
	}
}

// leftProcesses returns the processes started from the directory of the run.
func (a *App) leftProcesses() []string {
	out, err := exec.Command("/usr/bin/pgrep", "-f", a.Root).Output()
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return nil // none
	}
	if err != nil {
		return []string{"pgrep failed: " + err.Error()}
	}
	return strings.Fields(string(out))
}

func (a *App) cleanup() {
	a.Stop()
	if left := a.leftProcesses(); len(left) > 0 {
		a.t.Errorf("processes of the run are left: %v", left)
	}
	if a.t.Failed() {
		for _, name := range []string{"app.log", "data/probes.log", "data/canary.log", "data/policy.log", "data/requests.log", "data/prompts.log"} {
			data, err := os.ReadFile(filepath.Join(a.Root, name))
			if err != nil {
				a.t.Logf("%s: %v", name, err)
				continue
			}
			if len(data) > 16<<10 {
				data = data[len(data)-16<<10:]
			}
			a.t.Logf("---- %s ----\n%s", name, data)
		}
		a.t.Logf("the directory of the run is kept: %s", a.Root)
		return
	}
	if err := os.RemoveAll(a.Root); err != nil {
		a.t.Errorf("left behind: %s: %v", a.Root, err)
	}
}
