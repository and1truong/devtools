package main

// W4: the sessions and insights services over the real wiring: the server of
// startup.go on temp dirs, a browser's cookie and Origin, the shared fixtures
// of core and a fake claude built from core/insights/testdata/fakeclaude.
// Nothing here reaches the real ~/.claude, Trash or data directories.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"devtools/core/sessions"
	"devtools/core/testenv"

	"ccweb/internal/macos"
)

const (
	fixtures = "../core/testdata/sessions"
	// The fixture sessions: a name and tool calls, a plain one, a third.
	sessionOne   = "-Users-demo-work-garden/11111111-1111-4111-8111-111111111111.jsonl"
	sessionTwo   = "-Users-demo-work-garden/22222222-2222-4222-8222-222222222222.jsonl"
	sessionThree = "-Users-demo-work-garden/33333333-3333-4333-8333-333333333333.jsonl"
	idOne        = "11111111-1111-4111-8111-111111111111"
	idThree      = "33333333-3333-4333-8333-333333333333"
)

// goEnv is the environment before a test replaces HOME: the Go caches are found
// from the real one.
var goEnv = os.Environ()

var fakeClaude struct {
	once sync.Once
	dir  string
	path string
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if fakeClaude.dir != "" {
		os.RemoveAll(fakeClaude.dir)
	}
	os.Exit(code)
}

// buildFakeClaude builds core's fake claude once per test run.
func buildFakeClaude(t *testing.T) string {
	t.Helper()
	fakeClaude.once.Do(func() {
		if fakeClaude.dir, fakeClaude.err = os.MkdirTemp("", "ccweb-fakeclaude-*"); fakeClaude.err != nil {
			return
		}
		fakeClaude.path = filepath.Join(fakeClaude.dir, "claude")
		cmd := exec.Command("go", "build", "-o", fakeClaude.path, "./insights/testdata/fakeclaude")
		cmd.Dir = "../core"
		cmd.Env = append(goEnv, "CGO_ENABLED=0")
		if out, err := cmd.CombinedOutput(); err != nil {
			fakeClaude.err = &buildError{err: err, out: out}
		}
	})
	if fakeClaude.err != nil {
		t.Fatal(fakeClaude.err)
	}
	return fakeClaude.path
}

type buildError struct {
	err error
	out []byte
}

func (e *buildError) Error() string { return "go build: " + e.err.Error() + "\n" + string(e.out) }

// copyTree copies the fixture sessions into dst.
func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// app is a running ccweb with the fixture sessions and a signed-in browser.
type app struct {
	t      *testing.T
	dirs   testenv.Dirs
	base   string
	client *http.Client
	run    *running
}

// startApp runs the whole server on the isolated dirs. A nil trash is the
// default of testHost (the real trash is refused); CC_TRASH_DIR is set by
// testenv.Isolate unless env says otherwise.
func startApp(t *testing.T, env map[string]string, edit func(*host)) *app {
	t.Helper()
	dirs := testenv.Isolate(t)
	copyTree(t, fixtures, dirs.Sessions)
	if env == nil {
		env = map[string]string{}
	}
	env["CCWEB_PORT"], env["CCWEB_NO_OPEN"] = "0", "1"
	h, _, _, _ := testHost(t, env)
	if edit != nil {
		edit(&h)
	}
	r := start(t, h, dirs)
	base, client := signIn(t, r.launchURL(t))
	return &app{t: t, dirs: dirs, base: base, client: client, run: r}
}

// call posts an RPC and decodes the JSON reply into a generic value.
func (a *app) call(method string, args ...any) (int, any) {
	a.t.Helper()
	code, raw := a.callRaw(context.Background(), method, args...)
	var v any
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		a.t.Fatalf("%s: reply is not JSON (%d): %q", method, code, raw)
	}
	return code, v
}

func (a *app) callRaw(ctx context.Context, method string, args ...any) (int, string) {
	a.t.Helper()
	if args == nil {
		args = []any{}
	}
	body, err := json.Marshal(args)
	if err != nil {
		a.t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.base+"/rpc/"+strings.Replace(method, ".", "/", 1), bytes.NewReader(body))
	if err != nil {
		a.t.Fatal(err)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return 0, err.Error()
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

// ok calls a method that must succeed and returns the result as a JSON object.
func (a *app) ok(method string, args ...any) map[string]any {
	a.t.Helper()
	code, v := a.call(method, args...)
	if code != 200 {
		a.t.Fatalf("%s: %d %v", method, code, v)
	}
	m, _ := v.(map[string]any)
	return m
}

// fails calls a method that must answer 422 and returns its error text.
func (a *app) fails(method string, args ...any) string {
	a.t.Helper()
	code, v := a.call(method, args...)
	m, _ := v.(map[string]any)
	msg, _ := m["error"].(string)
	if code != 422 || msg == "" {
		a.t.Fatalf("%s: %d %v, want a 422 with an error", method, code, v)
	}
	return msg
}

func list(t *testing.T, v any) []any {
	t.Helper()
	l, ok := v.([]any)
	if !ok {
		t.Fatalf("%v is not a list", v)
	}
	return l
}

func rowOf(t *testing.T, a *app, file string) map[string]any {
	t.Helper()
	for _, r := range list(t, a.ok("Sessions.List", "claude")["sessions"]) {
		if row := r.(map[string]any); row["file"] == file {
			return row
		}
	}
	t.Fatalf("%s is not in the list", file)
	return nil
}

func TestSessionsList(t *testing.T) {
	a := startApp(t, nil, nil)
	res := a.ok("Sessions.List", "claude")
	rows := list(t, res["sessions"])
	if len(rows) != 3 {
		t.Fatalf("%d sessions, want 3", len(rows))
	}
	if _, ok := res["now"].(float64); !ok {
		t.Errorf("now = %v", res["now"])
	}
	got := map[string]bool{}
	for _, r := range rows {
		got[r.(map[string]any)["file"].(string)] = true
	}
	for _, f := range []string{sessionOne, sessionTwo, sessionThree} {
		if !got[f] {
			t.Errorf("%s is not listed", f)
		}
	}
	// A list that is empty is [] and not null: the screens map over it.
	for _, r := range rows {
		if tags, ok := r.(map[string]any)["tags"].([]any); !ok || tags == nil {
			t.Errorf("tags = %v, want []", r.(map[string]any)["tags"])
		}
	}
}

func TestSessionsDetailEntriesAndMessage(t *testing.T) {
	a := startApp(t, nil, nil)
	d := a.ok("Sessions.Detail", "claude", sessionOne)
	if d["id"] != idOne || d["file"] != sessionOne {
		t.Fatalf("detail id/file = %v / %v", d["id"], d["file"])
	}
	total := int(d["entryCount"].(float64))
	if total < 4 {
		t.Fatalf("entryCount = %d", total)
	}
	for _, name := range []string{"turns", "userMessages"} {
		if _, ok := d[name].([]any); !ok {
			t.Errorf("%s = %v, want a list", name, d[name])
		}
	}

	// Paging: pages of 2 cover every entry once, in order, and the total agrees.
	var seen []int
	for from := 0; from < total; {
		page := a.ok("Sessions.Entries", "claude", sessionOne, from, 2)
		if int(page["total"].(float64)) != total || int(page["from"].(float64)) != from {
			t.Fatalf("page %d: %v %v", from, page["from"], page["total"])
		}
		entries := list(t, page["entries"])
		if len(entries) == 0 || len(entries) > 2 {
			t.Fatalf("page %d holds %d entries", from, len(entries))
		}
		for _, e := range entries {
			seen = append(seen, int(e.(map[string]any)["index"].(float64)))
		}
		from += len(entries)
	}
	for i, idx := range seen {
		if idx != i {
			t.Fatalf("entry indexes = %v", seen)
		}
	}
	if len(seen) != total {
		t.Errorf("paged %d entries of %d", len(seen), total)
	}
	// A page past the end is an empty list, not null.
	past := a.ok("Sessions.Entries", "claude", sessionOne, total+10, 5)
	if e, ok := past["entries"].([]any); !ok || len(e) != 0 {
		t.Errorf("entries past the end = %v", past["entries"])
	}

	// Message: one of the messages of the session, with its neighbours.
	refs := list(t, d["userMessages"])
	if len(refs) == 0 {
		t.Fatal("the fixture has no user message")
	}
	id := refs[0].(map[string]any)["id"].(string)
	m := a.ok("Sessions.Message", "claude", sessionOne, id)
	if m["found"] != true || m["sessionId"] != idOne {
		t.Fatalf("message = %v", m)
	}
	if e, _ := m["entry"].(map[string]any); e == nil || e["id"] != id {
		t.Errorf("message entry = %v", m["entry"])
	}
	for _, name := range []string{"nav", "userMessages"} {
		if _, ok := m[name].([]any); !ok {
			t.Errorf("%s = %v, want a list", name, m[name])
		}
	}
	if miss := a.ok("Sessions.Message", "claude", sessionOne, "no-such-message"); miss["found"] != false {
		t.Errorf("a missing message: %v", miss["found"])
	}
	// A bad file is an error with its text, not a crash.
	if msg := a.fails("Sessions.Detail", "claude", "../outside.jsonl"); msg != sessions.ErrBadFile.Error() {
		t.Errorf("a path outside the root: %q", msg)
	}
	if msg := a.fails("Sessions.Entries", "claude", "-Users-demo-work-garden/00000000-0000-4000-8000-000000000000.jsonl", 0, 5); msg != sessions.ErrNotFound.Error() {
		t.Errorf("a missing session: %q", msg)
	}
}

func TestSessionsRename(t *testing.T) {
	a := startApp(t, nil, nil)
	// ok decodes a null reply as no object: Rename returns nothing.
	if code, v := a.call("Sessions.Rename", "claude", idOne, "  Renamed in the browser  "); code != 200 || v != nil {
		t.Fatalf("Rename: %d %v", code, v)
	}
	if got := rowOf(t, a, sessionOne)["name"]; got != "Renamed in the browser" {
		t.Errorf("name in the list = %v", got)
	}
	if got := a.ok("Sessions.Detail", "claude", sessionOne)["name"]; got != "Renamed in the browser" {
		t.Errorf("name in the detail = %v", got)
	}
	// "" clears it, and a bad id is refused.
	if code, _ := a.call("Sessions.Rename", "claude", idOne, ""); code != 200 {
		t.Errorf("clearing: %d", code)
	}
	if got := rowOf(t, a, sessionOne)["name"]; got != "" {
		t.Errorf("cleared name = %v", got)
	}
	if msg := a.fails("Sessions.Rename", "claude", "../not an id", "x"); msg != sessions.ErrBadID.Error() {
		t.Errorf("bad id: %q", msg)
	}
}

// snapshot is the bytes and the modification time of every file below dir.
type fileState struct {
	sum [sha256.Size]byte
	mod time.Time
}

func snapshot(t *testing.T, dir string) map[string]fileState {
	t.Helper()
	out := map[string]fileState{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, path)
		out[rel] = fileState{sha256.Sum256(data), info.ModTime()}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestSessionsTrashIntoTheTrashDirectory(t *testing.T) {
	a := startApp(t, nil, nil) // CC_TRASH_DIR is the temp dir of testenv
	before := snapshot(t, a.dirs.Sessions)

	// Reading and renaming first: neither may touch a transcript.
	a.ok("Sessions.List", "claude")
	a.ok("Sessions.Detail", "claude", sessionTwo)
	a.call("Sessions.Rename", "claude", "22222222-2222-4222-8222-222222222222", "to be trashed")
	if got := snapshot(t, a.dirs.Sessions); len(got) != len(before) {
		t.Fatalf("files before the trash: %d, after reading: %d", len(before), len(got))
	}
	for name, s := range before {
		if got := snapshot(t, a.dirs.Sessions)[name]; got != s {
			t.Errorf("%s changed while reading or renaming", name)
		}
	}

	if code, v := a.call("Sessions.Trash", "claude", sessionTwo); code != 200 || v != nil {
		t.Fatalf("Trash: %d %v", code, v)
	}
	after := snapshot(t, a.dirs.Sessions)
	if _, still := after[sessionTwo]; still {
		t.Errorf("%s is still in the sessions", sessionTwo)
	}
	for name, s := range before {
		if name == sessionTwo {
			continue
		}
		if after[name] != s {
			t.Errorf("%s changed (bytes or mtime)", name)
		}
	}
	if len(after) != len(before)-1 {
		t.Errorf("%d files left, want %d", len(after), len(before)-1)
	}
	// The file is in the trash directory, byte for byte.
	moved := snapshot(t, a.dirs.Trash)
	got, ok := moved["22222222-2222-4222-8222-222222222222.jsonl"]
	if !ok || len(moved) != 1 || got.sum != before[sessionTwo].sum {
		t.Errorf("trash directory = %v", slices.Collect(keysOf(moved)))
	}
	// It is gone from the list too, and trashing it again is an error.
	for _, r := range list(t, a.ok("Sessions.List", "claude")["sessions"]) {
		if r.(map[string]any)["file"] == sessionTwo {
			t.Error("the trashed session is still listed")
		}
	}
	if msg := a.fails("Sessions.Trash", "claude", sessionTwo); msg != sessions.ErrNotFound.Error() {
		t.Errorf("trashing twice: %q", msg)
	}
	// A path outside the sessions root never reaches the mover.
	if msg := a.fails("Sessions.Trash", "claude", "../../etc/hosts"); msg != sessions.ErrBadFile.Error() {
		t.Errorf("outside the root: %q", msg)
	}
}

func keysOf[V any](m map[string]V) func(func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// fakeCommand writes a command that records its arguments, one per line, and
// exits with status.
func fakeCommand(t *testing.T, status string) (cmd, record string) {
	t.Helper()
	dir := t.TempDir()
	cmd, record = filepath.Join(dir, "trash"), filepath.Join(dir, "args")
	script := "#!/bin/sh\nfor a in \"$@\"; do printf '%s\\n' \"$a\" >> '" + record + "'; done\n" +
		"echo 'trash said no' >&2\nexit " + status + "\n"
	if err := os.WriteFile(cmd, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return cmd, record
}

// Without a trash directory the sessions go to the system's trash command,
// which gets the absolute path as its one argument.
func TestSessionsTrashWithTheSystemCommand(t *testing.T) {
	cmd, record := fakeCommand(t, "0")
	a := startApp(t, map[string]string{"CC_TRASH_DIR": ""}, func(h *host) {
		h.trash = macosTrash(cmd)
	})
	if code, v := a.call("Sessions.Trash", "claude", sessionThree); code != 200 || v != nil {
		t.Fatalf("Trash: %d %v", code, v)
	}
	data, err := os.ReadFile(record)
	if err != nil {
		t.Fatalf("the command was not run: %v", err)
	}
	argv := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	want := filepath.Join(a.dirs.Sessions, filepath.FromSlash(sessionThree))
	if len(argv) != 1 || !samePath(t, argv[0], want) || !filepath.IsAbs(argv[0]) {
		t.Errorf("argv = %q, want [%q]", argv, want)
	}
	// This fake does not move the file: the service reports what the command
	// did, and the trash directory of testenv was not used.
	if _, err := os.Stat(a.dirs.Trash); err == nil {
		t.Error("the trash directory was used although none was configured")
	}
}

func TestSessionsTrashCommandFailureAndAbsence(t *testing.T) {
	cmd, _ := fakeCommand(t, "1")
	a := startApp(t, map[string]string{"CC_TRASH_DIR": ""}, func(h *host) { h.trash = macosTrash(cmd) })
	if msg := a.fails("Sessions.Trash", "claude", sessionThree); !strings.Contains(msg, "trash said no") {
		t.Errorf("failure text = %q", msg)
	}
	if _, err := os.Stat(filepath.Join(a.dirs.Sessions, filepath.FromSlash(sessionThree))); err != nil {
		t.Errorf("a failed trash lost the file: %v", err)
	}

	missing := filepath.Join(t.TempDir(), "no-trash")
	b := startApp(t, map[string]string{"CC_TRASH_DIR": ""}, func(h *host) { h.trash = macosTrash(missing) })
	msg := b.fails("Sessions.Trash", "claude", sessionThree)
	if !strings.Contains(msg, "not found") || !strings.Contains(msg, "CC_TRASH_DIR") {
		t.Errorf("missing command text = %q", msg)
	}
}

// macosTrash is ccweb's mover with a fake command in place of /usr/bin/trash.
func macosTrash(cmd string) sessions.Mover { return macos.Trash{Path: cmd} }

func samePath(t *testing.T, a, b string) bool {
	t.Helper()
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// ---- insights ----

// sse is the event stream of one browser tab.
type sse struct {
	t      *testing.T
	frames chan string
	cancel context.CancelFunc
}

func (a *app) events() *sse {
	a.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.base+"/events", nil)
	if err != nil {
		a.t.Fatal(err)
	}
	resp, err := a.client.Do(req)
	if err != nil || resp.StatusCode != 200 {
		cancel()
		a.t.Fatalf("/events: %v %v", resp, err)
	}
	s := &sse{t: a.t, frames: make(chan string, 64), cancel: cancel}
	a.t.Cleanup(func() { cancel(); resp.Body.Close() })
	go func() {
		defer close(s.frames)
		sc := bufio.NewScanner(resp.Body)
		var frame []string
		for sc.Scan() {
			if line := sc.Text(); line != "" {
				frame = append(frame, line)
			} else if len(frame) > 0 {
				s.frames <- strings.Join(frame, "|")
				frame = nil
			}
		}
	}()
	// The comment that says the stream is open.
	s.next()
	return s
}

// next is the next frame.
func (s *sse) next() string {
	s.t.Helper()
	select {
	case f, ok := <-s.frames:
		if !ok {
			s.t.Fatal("the event stream ended")
		}
		return f
	case <-time.After(20 * time.Second):
		s.t.Fatal("no event")
		return ""
	}
}

// progress waits for the next InsightProgress and returns its data.
func (s *sse) progress() map[string]string {
	s.t.Helper()
	f := s.next()
	var name, data string
	for line := range strings.SplitSeq(f, "|") {
		if v, ok := strings.CutPrefix(line, "event: "); ok {
			name = v
		}
		if v, ok := strings.CutPrefix(line, "data: "); ok {
			data = v
		}
	}
	if name != "InsightProgress" {
		s.t.Fatalf("frame %q is not an InsightProgress", f)
	}
	var p map[string]string
	if err := json.Unmarshal([]byte(data), &p); err != nil {
		s.t.Fatalf("progress %q: %v", data, err)
	}
	return p
}

// insightsApp is an app with the fake claude, answering answer. With hold the
// fake waits for the file "release" of record before it answers.
func insightsApp(t *testing.T, hold bool) (a *app, record string) {
	t.Helper()
	path := buildFakeClaude(t)
	// PATH and the login shell find no other claude, whatever this machine has.
	empty := t.TempDir()
	record = t.TempDir()
	t.Setenv("PATH", empty)
	t.Setenv("SHELL", filepath.Join(empty, "no-shell"))
	t.Setenv("FAKE_CLAUDE_RECORD", record)
	t.Setenv("FAKE_CLAUDE_ANSWER", "TL;DR: A test of the fake.\n\n- Nothing happened.")
	mode := ""
	if hold {
		mode = "hold"
	}
	t.Setenv("FAKE_CLAUDE_MODE", mode)
	for _, name := range []string{"FAKE_CLAUDE_STDERR", "FAKE_CLAUDE_OMIT"} {
		t.Setenv(name, "")
	}
	a = startApp(t, map[string]string{"CCV_CLAUDE_PATH": path}, nil)
	return a, record
}

func release(t *testing.T, record string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(record, "release"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
}

// waitCalls returns once the fake has been started n times.
func waitCalls(t *testing.T, record string, n int) {
	t.Helper()
	for range 2000 {
		if files, _ := filepath.Glob(filepath.Join(record, "call-*")); len(files) >= n {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the fake claude was not started %d times", n)
}

// Create reports running, then done, on the event stream, and returns the
// insight.
func TestInsightsCreateReportsRunningThenDone(t *testing.T) {
	a, record := insightsApp(t, true)
	if st := a.ok("Insights.Status", false); st["claudeAvailable"] != true {
		t.Fatalf("status = %v", st)
	}
	events := a.events()

	type result struct {
		code int
		body string
	}
	done := make(chan result, 1)
	go func() {
		code, body := a.callRaw(context.Background(), "Insights.Create", "claude", sessionOne, "summary")
		done <- result{code, body}
	}()
	if p := events.progress(); p["file"] != sessionOne || p["kind"] != "summary" || p["state"] != "running" {
		t.Fatalf("first event = %v", p)
	}
	waitCalls(t, record, 1)
	// While it runs, the other tabs can ask.
	if code, v := a.call("Insights.Running", "claude", idOne); code != 200 || !slices.Equal(anyStrings(v), []string{"summary"}) {
		t.Errorf("Running while running = %d %v", code, v)
	}
	release(t, record)
	if p := events.progress(); p["state"] != "done" || p["kind"] != "summary" {
		t.Fatalf("second event = %v", p)
	}
	res := <-done
	if res.code != 200 {
		t.Fatalf("Create: %d %s", res.code, res.body)
	}
	var created map[string]any
	if err := json.Unmarshal([]byte(res.body), &created); err != nil {
		t.Fatal(err)
	}
	if created["kind"] != "summary" || !strings.Contains(created["content"].(string), "A test of the fake") {
		t.Errorf("insight = %v", created)
	}
	got := a.ok("Insights.Get", "claude", sessionOne)
	if l := list(t, got["insights"]); len(l) != 1 {
		t.Errorf("Get holds %v", got["insights"])
	}
	// Nothing runs any more: [] and {}, not null.
	if code, v := a.call("Insights.Running", "claude", idOne); code != 200 || !isEmptyList(v) {
		t.Errorf("Running = %d %v", code, v)
	}
	if code, v := a.call("Insights.RunningAll", "claude"); code != 200 || !isEmptyObject(v) {
		t.Errorf("RunningAll = %d %v", code, v)
	}
}

func isEmptyList(v any) bool   { l, ok := v.([]any); return ok && len(l) == 0 }
func isEmptyObject(v any) bool { m, ok := v.(map[string]any); return ok && len(m) == 0 }

// Giving the call up, as a tab does when it aborts its fetch, stops the run
// and reports canceled.
func TestInsightsAbortReportsCanceled(t *testing.T) {
	a, record := insightsApp(t, true)
	events := a.events()

	ctx, abort := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		a.callRaw(ctx, "Insights.Create", "claude", sessionOne, "learnings")
	}()
	if p := events.progress(); p["state"] != "running" || p["kind"] != "learnings" {
		t.Fatalf("first event = %v", p)
	}
	waitCalls(t, record, 1)
	if got := a.ok("Insights.RunningAll", "claude"); !slices.Equal(anyStrings(got[idOne]), []string{"learnings"}) {
		t.Errorf("RunningAll while running = %v", got)
	}
	abort()
	<-done
	if p := events.progress(); p["state"] != "canceled" || p["kind"] != "learnings" {
		t.Fatalf("event after the abort = %v", p)
	}
	// Nothing was stored, and the slot is free again.
	if l := list(t, a.ok("Insights.Get", "claude", sessionOne)["insights"]); len(l) != 0 {
		t.Errorf("a canceled run stored %v", l)
	}
	if code, v := a.call("Insights.RunningAll", "claude"); code != 200 || !isEmptyObject(v) {
		t.Errorf("RunningAll after the abort = %d %v", code, v)
	}
}

func anyStrings(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, s := range l {
		out = append(out, s.(string))
	}
	return out
}

// At most three runs at once: the fourth is refused before it starts anything.
func TestInsightsFourthConcurrentCreateIsRefused(t *testing.T) {
	a, record := insightsApp(t, true)
	events := a.events()

	type result struct {
		code int
		body string
	}
	results := make(chan result, 3)
	for _, file := range []string{sessionOne, sessionTwo, sessionThree} {
		go func() {
			code, body := a.callRaw(context.Background(), "Insights.Create", "claude", file, "summary")
			results <- result{code, body}
		}()
	}
	for range 3 {
		if p := events.progress(); p["state"] != "running" {
			t.Fatalf("event = %v", p)
		}
	}
	waitCalls(t, record, 3)

	const want = "Three insights are being generated already; wait for one to finish."
	if msg := a.fails("Insights.Create", "claude", sessionOne, "learnings"); msg != want {
		t.Errorf("fourth Create: %q", msg)
	}
	// It started nothing: no fourth claude, no fourth event.
	if files, _ := filepath.Glob(filepath.Join(record, "call-*")); len(files) != 3 {
		t.Errorf("%d claude calls, want 3", len(files))
	}
	// Other methods are not held up by the three runs.
	if rows := list(t, a.ok("Sessions.List", "claude")["sessions"]); len(rows) != 3 {
		t.Errorf("List during the runs: %d rows", len(rows))
	}

	release(t, record)
	for range 3 {
		if r := <-results; r.code != 200 {
			t.Errorf("Create: %d %s", r.code, r.body)
		}
	}
	for range 3 {
		if p := events.progress(); p["state"] != "done" {
			t.Errorf("event = %v", p)
		}
	}
	// With the runs over, a new one is accepted.
	if code, body := a.callRaw(context.Background(), "Insights.Create", "claude", sessionOne, "learnings"); code != 200 {
		t.Errorf("Create after the runs: %d %s", code, body)
	}
}

// Every list a screen maps over is [] and every object {}: encoding/json v2,
// as MyGo's.
func TestEmptyResultsAreNotNull(t *testing.T) {
	dirs := testenv.Isolate(t)
	if err := os.MkdirAll(dirs.Sessions, 0o700); err != nil {
		t.Fatal(err)
	}
	h, _, _, _ := testHost(t, map[string]string{"CCWEB_PORT": "0", "CCWEB_NO_OPEN": "1"})
	r := start(t, h, dirs)
	base, client := signIn(t, r.launchURL(t))
	a := &app{t: t, dirs: dirs, base: base, client: client, run: r}

	for method, want := range map[string]string{
		"Sessions.List":       `"sessions":[]`,
		"Insights.RunningAll": `{}`,
		"Insights.Running":    `[]`,
	} {
		args := []any{"claude"}
		if method == "Insights.Running" {
			args = append(args, idOne)
		}
		code, raw := a.callRaw(context.Background(), method, args...)
		if code != 200 || !strings.Contains(raw, want) || strings.Contains(raw, "null") {
			t.Errorf("%s: %d %s, want %s and no null", method, code, raw, want)
		}
	}
}
