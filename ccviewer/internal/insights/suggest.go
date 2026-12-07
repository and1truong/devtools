package insights

import (
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"ccviewer/internal/projects"
	"ccviewer/internal/sessions"
)

const suggestPrefix = "SUGGEST:"

// The limits of a suggestion (spec 03 line 23). Applying one accepts a longer
// title than suggesting does.
const (
	maxSuggestedTitle = 100
	maxSuggestedTags  = 6
	maxReason         = 160
)

// Suggestion is what the model proposes to record about a session. Every field
// is optional.
type Suggestion struct {
	Title   string   `json:"title,omitempty"`
	Project string   `json:"project,omitempty"`
	Tags    []string `json:"tags,omitempty"`
	Reason  string   `json:"reason,omitempty"`
	// ProjectKnown says whether Project is a project there already is. It is
	// computed for each answer and never stored.
	ProjectKnown *bool `json:"projectKnown,omitempty"`
}

// splitSuggestion takes the suggestion off an answer
// (docs/plan/03-gap-decisions.md G6): its last line, when that is "SUGGEST:"
// and a JSON object. content is the answer without the line, and the answer as
// it is when there is no such line. The suggestion is cleaned; it is nil when
// nothing worth recording is left.
func splitSuggestion(answer string) (content string, s *Suggestion) {
	text := strings.TrimRightFunc(answer, unicode.IsSpace)
	cut := strings.LastIndexByte(text, '\n')
	rest, ok := strings.CutPrefix(strings.TrimSpace(text[cut+1:]), suggestPrefix)
	if !ok {
		return answer, nil
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal([]byte(strings.TrimSpace(rest)), &fields) != nil || fields == nil {
		return answer, nil
	}
	return strings.TrimRightFunc(text[:max(cut, 0)], unicode.IsSpace), clean(fields)
}

// clean keeps the parts of a suggestion that follow the rules (spec 03 line
// 23). A part of an unexpected type counts as absent.
func clean(fields map[string]json.RawMessage) *Suggestion {
	text := func(name string) (v string) {
		if json.Unmarshal(fields[name], &v) != nil {
			return ""
		}
		return v
	}
	var s Suggestion
	if title, err := sessions.CleanName(text("title")); err == nil && utf8.RuneCountInString(title) <= maxSuggestedTitle {
		s.Title = title
	}
	if project, err := projects.CleanName(text("project")); err == nil {
		s.Project = project
	}
	var tags []string
	if json.Unmarshal(fields["tags"], &tags) == nil {
		if tags, err := projects.NormalizeTags(tags); err == nil && len(tags) > 0 {
			s.Tags = tags[:min(len(tags), maxSuggestedTags)]
		}
	}
	if s.Title == "" && s.Project == "" && len(s.Tags) == 0 {
		return nil
	}
	s.Reason = strings.Join(strings.Fields(text("reason")), " ")
	if runes := []rune(s.Reason); len(runes) > maxReason {
		s.Reason = string(runes[:maxReason])
	}
	return &s
}
