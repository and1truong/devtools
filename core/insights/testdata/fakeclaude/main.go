// Command fakeclaude stands in for the claude CLI in tests. It never talks to a
// model: it answers with what the environment tells it to.
//
//	FAKE_CLAUDE_RECORD  directory it records its calls in
//	FAKE_CLAUDE_MODE    ok (default), array, fail, refuse, toolong, garbage,
//	                    sleep, hold
//	FAKE_CLAUDE_ANSWER  the text of the answer
//	FAKE_CLAUDE_STDERR  what fail writes to stderr
//	FAKE_CLAUDE_OMIT    a flag --help does not list
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The layout is that of the real help: an option's line is indented by two
// spaces, a description further, and descriptions mention other flags.
const help = `Usage: claude [options] [command] [prompt]

Options:
  --allowedTools, --allowed-tools <tools...>
      Comma or space-separated list of tool names to allow
  --bare                                Minimal mode. Skips --model checks; see
                                        --safe-mode and --system-prompt.
  --model <model>                       Model for the current session.
  --no-session-persistence              Don't save sessions to disk (only works
                                        with --print)
  --output-format <format>              Output format (only works with --print)
  -p, --print                           Print response and exit
  --safe-mode                           Start with all customizations disabled
  --strict-mcp-config                   Only use MCP servers from --mcp-config
  --system-prompt <prompt>              System prompt to use for the session
  --system-prompt-snapshot <on|off>     Record the system prompt once
  --tools <tools...>                    Built-in tools to make available
`

type call struct {
	Args  []string `json:"args"`
	Stdin string   `json:"stdin"`
	Dir   string   `json:"dir"`
	Files int      `json:"files"` // in the working directory
	Path  string   `json:"path"`
}

func main() {
	record := os.Getenv("FAKE_CLAUDE_RECORD")
	if len(os.Args) > 1 && os.Args[1] == "child" {
		time.Sleep(time.Minute)
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "--help" {
		note(record, "help", nil)
		for line := range strings.Lines(help) {
			omit := os.Getenv("FAKE_CLAUDE_OMIT")
			if omit != "" && strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") &&
				strings.Contains(line+" ", omit+" ") {
				continue
			}
			fmt.Print(line)
		}
		return
	}

	stdin, _ := io.ReadAll(os.Stdin)
	dir, _ := os.Getwd()
	files, _ := os.ReadDir(".")
	data, _ := json.Marshal(call{Args: os.Args[1:], Stdin: string(stdin), Dir: dir, Files: len(files), Path: os.Getenv("PATH")})
	note(record, "call", data)

	answer := os.Getenv("FAKE_CLAUDE_ANSWER")
	if answer == "" {
		answer = "TL;DR: It was a test.\n\n## What was done\n- Nothing."
	}
	result := map[string]any{
		"type": "result", "subtype": "success", "is_error": false, "result": answer,
		"modelUsage": map[string]any{
			"claude-test-side": map[string]any{"outputTokens": 3},
			"claude-test-1":    map[string]any{"outputTokens": 90},
		},
	}
	switch os.Getenv("FAKE_CLAUDE_MODE") {
	case "array":
		emit([]any{map[string]any{"type": "system"}, result})
		return
	case "fail":
		fmt.Fprint(os.Stderr, os.Getenv("FAKE_CLAUDE_STDERR"))
		os.Exit(1)
	case "refuse":
		result["is_error"], result["result"] = true, "Not logged in"
		emit(result)
		os.Exit(1)
	case "toolong":
		result["is_error"], result["result"] = true, "API Error: Prompt is too long: 250000 tokens > 200000 maximum"
		emit(result)
		os.Exit(1)
	case "garbage":
		fmt.Println("hello")
		return
	case "sleep":
		// With a process of its own, which has to die with it.
		child := exec.Command(os.Args[0], "child")
		child.Stdout, child.Stderr = os.Stdout, os.Stderr
		if err := child.Start(); err != nil {
			panic(err)
		}
		note(record, "pid", []byte(strconv.Itoa(child.Process.Pid)))
		time.Sleep(time.Minute)
		return
	case "hold":
		// Until the test creates the file "release".
		for range 3000 {
			if _, err := os.Stat(filepath.Join(record, "release")); err == nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	emit(result)
}

func emit(v any) {
	data, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	fmt.Println(string(data))
}

// note writes data to a new file whose name starts with kind. The file appears
// complete.
func note(dir, kind string, data []byte) {
	if dir == "" {
		return
	}
	name := fmt.Sprintf("%s-%d-%d", kind, time.Now().UnixNano(), os.Getpid())
	tmp := filepath.Join(dir, "tmp-"+name)
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		panic(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		panic(err)
	}
}
