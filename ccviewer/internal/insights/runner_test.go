package insights

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"ccviewer/internal/testenv"
)

var ctx = context.Background()

// The fake claude is built once for the package.
var fake struct {
	once sync.Once
	dir  string
	path string
	err  error
}

func TestMain(m *testing.M) {
	code := m.Run()
	if fake.dir != "" {
		os.RemoveAll(fake.dir)
	}
	os.Exit(code)
}

func buildFake() {
	if fake.dir, fake.err = os.MkdirTemp("", "fakeclaude-*"); fake.err != nil {
		return
	}
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	fake.path = filepath.Join(fake.dir, name)
	cmd := exec.Command("go", "build", "-o", fake.path, "./testdata/fakeclaude")
	cmd.Env = append(goEnv, "CGO_ENABLED=0")
	if out, err := cmd.CombinedOutput(); err != nil {
		fake.err = fmt.Errorf("go build: %v\n%s", err, out)
	}
}

// goEnv is the environment of the test run, before any test changes it: the Go
// caches are found from the real HOME, which tests replace.
var goEnv = os.Environ()

// claude is the fake executable and what it records.
type claude struct {
	t      *testing.T
	path   string
	record string
}

// fakeClaude builds the fake and isolates the test: no real data, no login
// shell and no installed claude can be reached.
func fakeClaude(t *testing.T) (claude, testenv.Dirs) {
	t.Helper()
	fake.once.Do(buildFake)
	if fake.err != nil {
		t.Fatal(fake.err)
	}
	d := testenv.Isolate(t)
	record := filepath.Join(d.Root, "record")
	empty := filepath.Join(d.Root, "empty")
	for _, dir := range []string{record, empty} {
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FAKE_CLAUDE_RECORD", record)
	for _, name := range []string{"FAKE_CLAUDE_MODE", "FAKE_CLAUDE_ANSWER", "FAKE_CLAUDE_STDERR", "FAKE_CLAUDE_OMIT"} {
		t.Setenv(name, "")
	}
	// A login shell that knows nothing, and a PATH without a claude.
	t.Setenv("SHELL", filepath.Join(empty, "no-shell"))
	t.Setenv("PATH", empty)
	return claude{t: t, path: fake.path, record: record}, d
}

// recorded returns the content of what the fake noted of a kind, in order.
func (c claude) recorded(kind string) []string {
	c.t.Helper()
	files, err := filepath.Glob(filepath.Join(c.record, kind+"-*"))
	if err != nil {
		c.t.Fatal(err)
	}
	slices.Sort(files)
	var out []string
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			c.t.Fatal(err)
		}
		out = append(out, string(data))
	}
	return out
}

type recordedCall struct {
	Args  []string `json:"args"`
	Stdin string   `json:"stdin"`
	Dir   string   `json:"dir"`
	Files int      `json:"files"`
	Path  string   `json:"path"`
}

func (c claude) calls() []recordedCall {
	c.t.Helper()
	var out []recordedCall
	for _, data := range c.recorded("call") {
		var call recordedCall
		if err := json.Unmarshal([]byte(data), &call); err != nil {
			c.t.Fatal(err)
		}
		out = append(out, call)
	}
	return out
}

// wait returns once the fake noted something of the kind.
func (c claude) wait(kind string, n int) []string {
	c.t.Helper()
	for range 1000 {
		if got := c.recorded(kind); len(got) >= n {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatalf("the fake claude did not record %d %q", n, kind)
	return nil
}

func testRunner(path string) *runner {
	r := newRunner(path, "haiku")
	r.systemDirs = nil
	return r
}

func TestRun(t *testing.T) {
	c, _ := fakeClaude(t)
	r := testRunner(c.path)
	t.Setenv("FAKE_CLAUDE_ANSWER", "TL;DR: yes")

	got, err := r.run(ctx, "the prompt")
	if err != nil {
		t.Fatal(err)
	}
	if got.text != "TL;DR: yes" || got.model != "haiku (claude-test-1)" {
		t.Errorf("answer = %+v", got)
	}
	if _, err := r.run(ctx, "again"); err != nil {
		t.Fatal(err)
	}
	if n := len(c.recorded("help")); n != 1 {
		t.Errorf("--help ran %d times", n)
	}

	call := c.calls()[0]
	// Exactly the flags of decision C1, with the system prompt of G6.
	want := []string{
		"-p", "--output-format", "json", "--no-session-persistence", "--safe-mode", "--tools", "",
		"--strict-mcp-config", "--system-prompt",
		"You turn Claude Code session transcripts into the exact text format the user message asks for. " +
			"Output only that text: no questions, no preamble, English.",
		"--model", "haiku",
	}
	if !slices.Equal(call.Args, want) {
		t.Errorf("args = %q", call.Args)
	}
	if call.Stdin != "the prompt" {
		t.Errorf("stdin = %q", call.Stdin)
	}
	if call.Files != 0 || !strings.Contains(filepath.Base(call.Dir), "ccviewer-insight-") {
		t.Errorf("working directory %q with %d files", call.Dir, call.Files)
	}
	if _, err := os.Stat(call.Dir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the working directory stayed: %v", err)
	}
	if first := filepath.SplitList(call.Path)[0]; first != filepath.Dir(c.path) {
		t.Errorf("PATH starts with %q", first)
	}
}

func TestRunOutputForms(t *testing.T) {
	c, _ := fakeClaude(t)
	r := testRunner(c.path)

	t.Setenv("FAKE_CLAUDE_MODE", "array")
	if got, err := r.run(ctx, "x"); err != nil || !strings.HasPrefix(got.text, "TL;DR:") {
		t.Errorf("list of messages: %+v, %v", got, err)
	}
	for mode, want := range map[string]string{
		"refuse":  "Claude Code CLI failed: Not logged in",
		"garbage": "Claude Code CLI failed: unexpected output",
	} {
		t.Setenv("FAKE_CLAUDE_MODE", mode)
		if _, err := r.run(ctx, "x"); err == nil || err.Error() != want {
			t.Errorf("%s: error = %v", mode, err)
		}
	}
}

func TestRunErrorIsRedactedAndCut(t *testing.T) {
	c, _ := fakeClaude(t)
	r := testRunner(c.path)
	t.Setenv("FAKE_CLAUDE_MODE", "fail")

	key := "sk-ant-" + "api03-notARealKey"
	t.Setenv("FAKE_CLAUDE_STDERR", "bad key "+key+" and Bearer abc.def")
	_, err := r.run(ctx, "x")
	if err == nil || err.Error() != "Claude Code CLI failed: bad key *** and Bearer ***" {
		t.Errorf("error = %v", err)
	}

	// A token across the cut is masked before the text is cut.
	t.Setenv("FAKE_CLAUDE_STDERR", strings.Repeat("é ", 245)+key+" "+strings.Repeat("x ", 500))
	_, err = r.run(ctx, "x")
	if err == nil || strings.Contains(err.Error(), "sk-ant") {
		t.Fatalf("error = %v", err)
	}
	if n := utf8.RuneCountInString(strings.TrimPrefix(err.Error(), "Claude Code CLI failed: ")); n != maxErrorChars+1 {
		t.Errorf("%d characters", n)
	}

	t.Setenv("FAKE_CLAUDE_STDERR", "")
	if _, err = r.run(ctx, "x"); err == nil || err.Error() != "Claude Code CLI failed: exit status 1" {
		t.Errorf("without stderr: %v", err)
	}
}

func TestRunTooLongForTheModel(t *testing.T) {
	c, _ := fakeClaude(t)
	r := testRunner(c.path)
	var logged bytes.Buffer
	log.SetOutput(&logged)
	defer log.SetOutput(os.Stderr)

	want := "This session is too long for the model. Try a model with a larger context (insight_model)."
	t.Setenv("FAKE_CLAUDE_MODE", "toolong")
	if _, err := r.run(ctx, "x"); err == nil || err.Error() != want {
		t.Errorf("in the result: %v", err)
	}
	if !strings.Contains(logged.String(), "250000 tokens > 200000 maximum") {
		t.Errorf("log = %q", logged.String())
	}

	logged.Reset()
	key := "sk-ant-" + "api03-notARealKey"
	t.Setenv("FAKE_CLAUDE_MODE", "fail")
	t.Setenv("FAKE_CLAUDE_STDERR", "input length exceeds the context limit of "+key)
	if _, err := r.run(ctx, "x"); !errors.Is(err, ErrTooLong) {
		t.Errorf("on stderr: %v", err)
	}
	if got := logged.String(); !strings.Contains(got, "context limit of ***") || strings.Contains(got, "sk-ant") {
		t.Errorf("log = %q", got)
	}
}

func TestMissingFlag(t *testing.T) {
	for _, flag := range []string{"--safe-mode", "--system-prompt"} {
		if !slices.Contains(cliFlags, flag) {
			t.Errorf("%s is not checked", flag)
		}
	}
	c, _ := fakeClaude(t)
	// Each flag counts only where the help lists it, not where a description
	// mentions it.
	for _, flag := range cliFlags {
		t.Setenv("FAKE_CLAUDE_OMIT", flag)
		_, err := testRunner(c.path).run(ctx, "x")
		if want := "unsupported Claude Code version: missing " + flag; err == nil || err.Error() != want {
			t.Errorf("without %s: %v", flag, err)
		}
	}
	if len(c.calls()) != 0 {
		t.Error("an unsupported version was sent a prompt")
	}
	// A failed check is made again: the CLI may have been updated.
	r := testRunner(c.path)
	if _, err := r.run(ctx, "x"); err == nil {
		t.Fatal("no error")
	}
	t.Setenv("FAKE_CLAUDE_OMIT", "")
	if _, err := r.run(ctx, "x"); err != nil {
		t.Error(err)
	}
}
