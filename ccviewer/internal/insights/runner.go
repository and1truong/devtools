package insights

// The runner asks the Claude Code CLI on this machine (decisions C1-C4). The
// app handles no credential: the CLI is signed in the way the user set it up,
// and the child inherits the environment as it is, except for PATH.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"ccviewer/internal/redact"
)

// The errors a page shows as they are.
var (
	ErrNoClaude = errors.New("Claude Code CLI not found. Set claude_path in config.yaml.")
	ErrTimeout  = errors.New("Claude Code CLI timed out after 5 minutes")
	ErrTooLong  = errors.New("This session is too long for the model. Try a model with a larger context (insight_model).")
)

// errUnsupported starts the error that names the flag a version lacks.
var errUnsupported = errors.New("unsupported Claude Code version")

// errUndecided marks a check that found no claude while a run may still: the
// login shell did not answer and a run asks it once more.
var errUndecided = errors.New("the login shell has not answered")

const (
	runTimeout   = 5 * time.Minute
	shellTimeout = 5 * time.Second
	// waitDelay is how long output is still read once the process has ended or
	// been killed, should something it started hold the pipes.
	waitDelay = 2 * time.Second

	maxErrorChars = 500
	maxStdout     = 32 << 20
	maxStderr     = 64 << 10
)

// cliFlags are the flags every run needs; a version without one of them is not
// used.
var cliFlags = []string{
	"--print", "--output-format", "--no-session-persistence", "--safe-mode",
	"--tools", "--strict-mcp-config", "--system-prompt", "--model",
}

// runArgs are the arguments of a run (decision C1): no transcript of the run,
// none of the user's customizations (CLAUDE.md, skills, plugins, hooks, MCP
// servers), no tools, and our system prompt in place of the coding agent's.
func runArgs(model string) []string {
	return []string{
		"-p",
		"--output-format", "json",
		"--no-session-persistence",
		"--safe-mode",
		"--tools", "",
		"--strict-mcp-config",
		"--system-prompt", systemPrompt,
		"--model", model,
	}
}

// answer is what a run returns.
type answer struct {
	text string
	// model is the configured one, with the id it stood for when the CLI says.
	model string
}

// runner runs the claude executable.
type runner struct {
	configured string // claude_path or CCV_CLAUDE_PATH, "" to find it
	model      string
	timeout    time.Duration
	// shellTimeout bounds asking the login shell.
	shellTimeout time.Duration
	// systemDirs are the places outside the home directory where claude is
	// usually installed. Tests replace them.
	systemDirs []string

	// dir and observe are set by the smoke test only (build tag smoke): the
	// working directory of a run, "" for a fresh temporary one, and who sees
	// what a run printed.
	dir     string
	observe func(stdout []byte)

	// shellTurn is held while the login shell is asked, and guards shell. It is
	// not mu, which flag checks need meanwhile, and a channel, so that waiting
	// for it ends with the run.
	shellTurn chan struct{}
	shell     *loginShell // what came of asking the login shell

	mu      sync.Mutex
	checked map[string]bool // executables whose flags were checked
}

// newRunner does no I/O.
func newRunner(configured, model string) *runner {
	return &runner{
		configured:   configured,
		model:        model,
		timeout:      runTimeout,
		shellTimeout: shellTimeout,
		systemDirs:   []string{"/opt/homebrew/bin", "/usr/local/bin"},
		shellTurn:    make(chan struct{}, 1),
		checked:      map[string]bool{},
	}
}

// run sends the prompt and returns the answer. It ends with ctx.Err() when ctx
// is done, after the process and everything it started are killed.
func (r *runner) run(ctx context.Context, prompt string) (answer, error) {
	limited, cancel := context.WithTimeout(ctx, r.timeout)
	defer cancel()
	a, err := r.generate(limited, prompt)
	switch {
	case ctx.Err() != nil:
		return answer{}, ctx.Err()
	case err != nil && limited.Err() != nil:
		return answer{}, ErrTimeout
	}
	return a, err
}

func (r *runner) generate(ctx context.Context, prompt string) (answer, error) {
	bin, env, err := r.locate(ctx)
	if err != nil {
		return answer{}, err
	}
	dir, remove, err := r.workDir()
	if err != nil {
		return answer{}, err
	}
	defer remove()
	if err := r.checkFlags(ctx, bin, env, dir); err != nil {
		return answer{}, err
	}

	out := &capped{max: maxStdout}
	errOut := &capped{max: maxStderr}
	err = execute(ctx, bin, runArgs(r.model), env, dir, strings.NewReader(prompt), out, errOut)
	if r.observe != nil {
		r.observe(out.buf.Bytes())
	}
	result, parsed := parseResult(out.buf.Bytes())
	switch {
	case err != nil || parsed && result.failed():
		// The CLI reports a refused request on stdout, most other trouble on
		// stderr.
		detail := ""
		if parsed && result.failed() {
			detail = firstOf(result.Result, result.Subtype)
		}
		detail = firstOf(detail, errOut.String(), errorText(err), "no reason given")
		if contextOverflow(detail) {
			// The page gets advice; what the CLI said stays in the log.
			log.Printf("the session is too long for the model: %v", cliError(detail))
			return answer{}, ErrTooLong
		}
		return answer{}, cliError(detail)
	case out.cut:
		return answer{}, cliError("the answer is too long")
	case !parsed:
		return answer{}, cliError("unexpected output")
	}
	a := answer{text: result.Result, model: r.model}
	if id := result.modelID(); id != "" && id != r.model {
		a.model = fmt.Sprintf("%s (%s)", r.model, id)
	}
	return a, nil
}

// overflowSigns are how the CLI or the API behind it say that a prompt does not
// fit the model.
var overflowSigns = []string{
	"prompt is too long", "input is too long", "context window", "context limit",
	"context length", "context_length", "maximum context",
}

func contextOverflow(detail string) bool {
	detail = strings.ToLower(detail)
	return slices.ContainsFunc(overflowSigns, func(sign string) bool { return strings.Contains(detail, sign) })
}

// workDir is where a run happens: an empty directory, so that nothing of a
// project is read. remove deletes what workDir created.
func (r *runner) workDir() (dir string, remove func(), err error) {
	if r.dir != "" {
		return r.dir, func() {}, nil
	}
	dir, err = os.MkdirTemp("", "ccviewer-insight-*")
	if err != nil {
		return "", nil, err
	}
	return dir, func() { os.RemoveAll(dir) }, nil
}

// check reports why a run could not start, nil when it could: claude is there
// and knows the flags. It sends nothing. Unlike locate it never asks the login
// shell a second time, which is left to a run, and says errUndecided where a
// run's second question may still find claude. The first question can take as
// long as shellTimeout.
func (r *runner) check(ctx context.Context) error {
	shell, _ := r.askShell(ctx, false)
	bin, env, err := r.lookUp(shell)
	if errors.Is(err, ErrNoClaude) && r.configured == "" && shell.fallback && !shell.again {
		return errUndecided
	}
	if err != nil {
		return err
	}
	dir, remove, err := r.workDir()
	if err != nil {
		return err
	}
	defer remove()
	return r.checkFlags(ctx, bin, env, dir)
}

// forget drops what is remembered of where claude is and what it can do, so
// that the next lookup finds out again: the answer of the login shell, whose
// PATH may have gained a claude since, and the flags checked. With silent, a
// shell that did not answer is asked again too.
func (r *runner) forget(ctx context.Context, silent bool) {
	select {
	case r.shellTurn <- struct{}{}:
	case <-ctx.Done():
		return
	}
	if r.shell != nil && (silent || !r.shell.fallback) {
		r.shell = nil
	}
	<-r.shellTurn
	r.mu.Lock()
	defer r.mu.Unlock()
	clear(r.checked)
}

// checkFlags asks an executable once whether it knows the flags of a run.
func (r *runner) checkFlags(ctx context.Context, bin string, env []string, dir string) error {
	r.mu.Lock()
	known := r.checked[bin]
	r.mu.Unlock()
	if known {
		return nil
	}
	out := &capped{max: maxStdout}
	errOut := &capped{max: maxStderr}
	if err := execute(ctx, bin, []string{"--help"}, env, dir, nil, out, errOut); err != nil {
		return cliError(firstOf(errOut.String(), errorText(err)))
	}
	if flag := missingFlag(out.String()); flag != "" {
		return fmt.Errorf("%w: missing %s", errUnsupported, flag)
	}
	r.mu.Lock()
	r.checked[bin] = true
	r.mu.Unlock()
	return nil
}

var (
	// An option's own line in the help is indented by two spaces and starts
	// with its names; descriptions, which mention other flags, are indented
	// further.
	optionLine = regexp.MustCompile(`(?m)^ {2}(?:-\w, )?(?:--[\w-]+, )*--[\w-]+`)
	longFlag   = regexp.MustCompile(`--[\w-]+`)
)

// missingFlag returns the first needed flag the help does not list, or "".
func missingFlag(help string) string {
	var listed []string
	for _, line := range optionLine.FindAllString(help, -1) {
		listed = append(listed, longFlag.FindAllString(line, -1)...)
	}
	for _, flag := range cliFlags {
		if !slices.Contains(listed, flag) {
			return flag
		}
	}
	return ""
}

// execute runs the program in a process group of its own, which is killed as a
// whole when ctx is done.
func execute(ctx context.Context, bin string, args, env []string, dir string, stdin io.Reader, stdout, stderr io.Writer) error {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = env
	cmd.Dir = dir
	cmd.Stdin = stdin
	cmd.Stdout = stdout
	cmd.Stderr = stderr
	cmd.WaitDelay = waitDelay
	ownGroup(cmd)
	err := cmd.Run()
	if err != nil && cmd.Process != nil {
		killGroup(cmd) // what it started may outlive it
	}
	// It succeeded and left something behind that held the output open.
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}

// cliError is an error of the CLI as a page may show it (decision C4): without
// tokens and no longer than 500 characters. The text is redacted before it is
// cut, so that a cut cannot leave part of a token.
func cliError(detail string) error {
	return errors.New("Claude Code CLI failed: " + clip(strings.TrimSpace(redact.String(detail)), maxErrorChars))
}

func errorText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func firstOf(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// capped keeps the first max bytes written to it and drops the rest. The buffer
// is not embedded: its other ways of writing have no cap.
type capped struct {
	buf bytes.Buffer
	max int
	cut bool
}

func (c *capped) Write(p []byte) (int, error) {
	keep := min(len(p), c.max-c.buf.Len())
	c.buf.Write(p[:keep])
	c.cut = c.cut || keep < len(p)
	return len(p), nil
}

func (c *capped) String() string { return c.buf.String() }

// cliResult is the result object of --output-format json.
type cliResult struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	IsError bool   `json:"is_error"`
	Result  string `json:"result"`
	// ModelUsage is keyed by model id.
	ModelUsage map[string]struct {
		OutputTokens int64 `json:"outputTokens"`
	} `json:"modelUsage"`
}

func (r cliResult) failed() bool {
	return r.IsError || r.Subtype != "" && r.Subtype != "success"
}

// modelID is the model that wrote most of the answer, or "".
func (r cliResult) modelID() string {
	best, most := "", int64(-1)
	for id, usage := range r.ModelUsage {
		if usage.OutputTokens > most || usage.OutputTokens == most && id < best {
			best, most = id, usage.OutputTokens
		}
	}
	return best
}

// parseResult reads the output of a run: the result object, or, as with the
// verbose setting on, the list of all messages that ends with it.
func parseResult(out []byte) (cliResult, bool) {
	out = bytes.TrimSpace(out)
	var all []json.RawMessage
	if len(out) == 0 {
		return cliResult{}, false
	}
	if out[0] != '[' {
		all = []json.RawMessage{out}
	} else if json.Unmarshal(out, &all) != nil {
		return cliResult{}, false
	}
	for _, raw := range slices.Backward(all) {
		var r cliResult
		if json.Unmarshal(raw, &r) == nil && r.Type == "result" {
			return r, true
		}
	}
	return cliResult{}, false
}

// locate returns the claude executable and the environment to run it with
// (decision C2). An app opened from the Finder does not have the PATH of a
// shell, so the usual places are looked in and the login shell is asked.
func (r *runner) locate(ctx context.Context) (string, []string, error) {
	shell, askedNow := r.askShell(ctx, false)
	bin, env, err := r.lookUp(shell)
	// An earlier question got no answer and claude is nowhere else: the shell
	// may know it this time. A configured path does not depend on the shell.
	if errors.Is(err, ErrNoClaude) && r.configured == "" && shell.fallback && !askedNow {
		shell, _ = r.askShell(ctx, true)
		return r.lookUp(shell)
	}
	return bin, env, err
}

// lookUp is locate with what is known of the login shell.
func (r *runner) lookUp(shell loginShell) (string, []string, error) {
	home, _ := os.UserHomeDir()
	var candidates []string
	if r.configured != "" {
		// A configured path is the only one: another claude must not run in
		// its place.
		candidates = []string{r.configured}
	} else {
		if home != "" {
			candidates = []string{
				filepath.Join(home, ".local", "bin", "claude"),
				filepath.Join(home, ".claude", "local", "claude"),
			}
		}
		for _, dir := range r.systemDirs {
			candidates = append(candidates, filepath.Join(dir, "claude"))
		}
		if shell.claude != "" {
			candidates = append(candidates, shell.claude)
		}
		if runtime.GOOS == "windows" {
			candidates = append(candidates, "claude") // from PATH
		}
	}
	for _, candidate := range candidates {
		found, err := exec.LookPath(candidate)
		if err != nil {
			continue
		}
		// The run has another working directory.
		bin, err := filepath.Abs(found)
		if err != nil {
			return "", nil, err
		}
		return bin, r.environment(bin, shell.path), nil
	}
	return "", nil, ErrNoClaude
}

// environment is the app's own with the PATH of the login shell, or without one
// the app's PATH and the usual places. The directory of the executable comes
// first: a script installed with its interpreter finds it there.
func (r *runner) environment(bin, shellPath string) []string {
	path := shellPath
	if path == "" {
		path = strings.Join(append([]string{os.Getenv("PATH")}, r.systemDirs...), string(os.PathListSeparator))
	}
	var dirs []string
	for _, dir := range append([]string{filepath.Dir(bin)}, filepath.SplitList(path)...) {
		if dir != "" && !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	// Of two values of a variable the later one counts.
	return append(os.Environ(), "PATH="+strings.Join(dirs, string(os.PathListSeparator)))
}

// loginShell is what the user's login shell knows.
type loginShell struct {
	path   string // its PATH
	claude string // the claude it would run
	// fallback marks that the shell was asked and did not answer, and again that
	// this was the second time.
	fallback, again bool
}

// The output of a shell's profile files comes before what these mark.
const (
	pathMark   = "__ccv_path="
	claudeMark = "__ccv_claude"
	// Understood by sh, bash, zsh and fish.
	shellScript = `printf '\n` + pathMark + `%s\n' "$PATH"; echo ` + claudeMark + `; command -v claude`
)

// askShell returns what the login shell knows, and whether this call ran it. It
// is run once, until forget: no answer (no shell, too slow) is kept
// too, as a fallback, so that a slow profile is waited for once. With again, a
// fallback is replaced by asking a second time, which also happens only once.
// A question cut short by ctx says nothing of the shell and is not kept. On
// Windows there is no shell to ask.
func (r *runner) askShell(ctx context.Context, again bool) (answered loginShell, ran bool) {
	if runtime.GOOS == "windows" {
		return loginShell{}, false
	}
	select {
	case r.shellTurn <- struct{}{}:
		defer func() { <-r.shellTurn }()
	case <-ctx.Done():
		return loginShell{}, false
	}
	retry := again && r.shell != nil && r.shell.fallback && !r.shell.again
	if r.shell != nil && !retry {
		return *r.shell, false
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	limited, cancel := context.WithTimeout(ctx, r.shellTimeout)
	defer cancel()
	out := &capped{max: maxStderr}
	// The status is that of the last command, which fails without a claude.
	_ = execute(limited, shell, []string{"-lc", shellScript}, os.Environ(), "", nil, out, io.Discard)
	answered, ok := readShell(out.String())
	if !ok {
		if ctx.Err() != nil {
			return loginShell{}, true
		}
		answered = loginShell{fallback: true, again: retry}
	}
	r.shell = &answered
	return answered, true
}

func readShell(out string) (loginShell, bool) {
	var s loginShell
	answered, afterMark := false, false
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, pathMark):
			s.path, answered = strings.TrimPrefix(line, pathMark), true
		case line == claudeMark:
			afterMark = true
		case afterMark && s.claude == "" && filepath.IsAbs(line):
			s.claude = line // an alias or a function is not a path
		}
	}
	return s, answered
}
