package transcript

import (
	"encoding/json"
	"strings"
)

// pair indexes the tool calls and results of the transcript by tool use id.
// They are matched by id alone: a message typed while a tool runs puts its
// result after the end of the turn that made the call
// (docs/plan/03-gap-decisions.md G3). Of two results with one id the first
// counts.
func (t *Transcript) pair() {
	t.calls, t.results = map[string]*Block{}, map[string]*Block{}
	for i := range t.Entries {
		m := t.Entries[i].Message
		if m == nil {
			continue
		}
		for j := range m.Blocks {
			x := &m.Blocks[j]
			if x.ToolUseID == "" {
				continue
			}
			switch x.Type {
			case BlockToolUse:
				t.calls[x.ToolUseID] = x
			case BlockToolResult:
				if t.results[x.ToolUseID] == nil {
					t.results[x.ToolUseID] = x
				}
			}
		}
	}
}

// Call returns the tool_use block with the id, or nil.
func (t *Transcript) Call(toolUseID string) *Block { return t.calls[toolUseID] }

// Result returns the tool_result block that answers the call, or nil.
func (t *Transcript) Result(toolUseID string) *Block { return t.results[toolUseID] }

// hintRunes is the longest hint.
const hintRunes = 120

// hintKeys are the arguments that say most about a call, the best first.
var hintKeys = []string{
	"command", "file_path", "notebook_path", "pattern", "url", "query",
	"description", "skill", "path", "prompt",
}

// Hint says in one line what a tool call is about, from its arguments, or "".
func Hint(input json.RawMessage) string {
	var args map[string]any
	if decode(input, &args) != nil {
		return ""
	}
	for _, key := range hintKeys {
		s, _ := args[key].(string)
		line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
		if line = strings.TrimSpace(line); line == "" {
			continue
		}
		if runes := []rune(line); len(runes) > hintRunes {
			line = string(runes[:hintRunes])
		}
		return line
	}
	return ""
}
