package insights

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"ccviewer/internal/transcript"
)

// The limits of the text sent for a session, in characters
// (docs/plan/03-gap-decisions.md G6).
const (
	maxResultChars = 2000
	maxTextChars   = 600_000
	headChars      = 100_000
	tailChars      = 500_000
)

// transcriptText is the transcript content contract (spec 01 section 4.3): what
// the user and the assistant said, the tool calls with their clipped results,
// and nothing else. Thinking, image data, system prompts, what the harness
// added and sub-agents are left out. It is "" when there is nothing to send.
func transcriptText(t *transcript.Transcript) string {
	var out strings.Builder
	var speaker transcript.Role // of the last heading written
	for i := range t.Entries {
		e := &t.Entries[i]
		m := e.Message
		if m == nil || m.Role != transcript.RoleUser && m.Role != transcript.RoleAssistant {
			continue
		}
		parts := contentParts(t, m)
		if len(parts) == 0 {
			continue
		}
		// The assistant writes many messages in a row, under one heading.
		if m.Role == transcript.RoleUser || speaker != m.Role {
			if out.Len() > 0 {
				out.WriteString("\n")
			}
			out.WriteString(heading(m.Role, e.Time))
			speaker = m.Role
		}
		for _, part := range parts {
			out.WriteString(part + "\n")
		}
	}
	return limit(strings.TrimRight(out.String(), "\n"))
}

func heading(role transcript.Role, at int64) string {
	if role == transcript.RoleAssistant {
		return "## Assistant\n"
	}
	if at <= 0 {
		return "## User\n"
	}
	return "## User (" + time.UnixMilli(at).UTC().Format("2006-01-02 15:04 UTC") + ")\n"
}

// contentParts are the lines one message contributes.
func contentParts(t *transcript.Transcript, m *transcript.Message) []string {
	var parts []string
	for _, x := range m.Blocks {
		switch x.Type {
		case transcript.BlockText:
			if text := strings.TrimSpace(x.Text); text != "" {
				parts = append(parts, text)
			}
		case transcript.BlockImage:
			parts = append(parts, "[image]")
		case transcript.BlockToolUse:
			call := "[tool " + x.Name + "]"
			if hint := transcript.Hint(x.Input); hint != "" {
				call = "[tool " + x.Name + ": " + hint + "]"
			}
			parts = append(parts, call)
			// A result is written with its call, wherever it sits.
			if r := t.Result(x.ToolUseID); r != nil {
				parts = append(parts, "[result] "+clip(resultOf(r), maxResultChars))
			}
		}
	}
	return parts
}

// resultOf is the text of a tool result; a shell command may have recorded its
// output apart.
func resultOf(r *transcript.Block) string {
	if text := strings.TrimSpace(r.Text); text != "" {
		return text
	}
	return strings.TrimSpace(r.Stdout + "\n" + r.Stderr)
}

// clip cuts s to n characters, marking that it did.
func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n]) + "…"
}

// limit keeps the start and the end of a text that is too long.
func limit(s string) string {
	if utf8.RuneCountInString(s) <= maxTextChars {
		return s
	}
	runes := []rune(s)
	omitted := len(runes) - headChars - tailChars
	return string(runes[:headChars]) +
		fmt.Sprintf("\n[… %d characters omitted …]\n", omitted) +
		string(runes[len(runes)-tailChars:])
}
