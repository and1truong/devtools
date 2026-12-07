package insights

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"ccviewer/internal/transcript"
)

// The limits of the text sent for a session (docs/plan/03-gap-decisions.md G6).
// A result is cut in characters. The whole is capped in UTF-8 bytes, a
// conservative measure of tokens that holds for English and Vietnamese alike.
const (
	maxResultChars = 2000
	maxTextBytes   = 450_000
	headBytes      = 75_000
	tailBytes      = 375_000
	// maxLineSnap is how far a cut moves to reach a line break. A clipped
	// result of one line fits. A longer line is cut inside, which keeps the
	// text around it.
	maxLineSnap = 8_000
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

// limit keeps the start and the end of a text that is too long. Each cut falls
// between characters, and at a line break when one is near.
func limit(s string) string {
	if len(s) <= maxTextBytes {
		return s
	}
	// The head ends before end, the tail starts at start.
	end := headBytes
	for end > 0 && !utf8.RuneStart(s[end]) {
		end--
	}
	from := max(end-maxLineSnap, 0)
	if i := strings.LastIndexByte(s[from:end+1], '\n'); i >= 0 {
		end = from + i
	}
	start := len(s) - tailBytes
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	from = start - 1 // a break right before the tail leaves it as it is
	if i := strings.IndexByte(s[from:min(start+maxLineSnap, len(s))], '\n'); i >= 0 {
		start = from + i + 1
	}
	return s[:end] +
		fmt.Sprintf("\n[… %d characters omitted …]\n", utf8.RuneCountInString(s[end:start])) +
		s[start:]
}
