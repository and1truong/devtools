package insights

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"ccviewer/internal/config"
	"ccviewer/internal/transcript"
)

func parse(t *testing.T, lines ...string) *transcript.Transcript {
	t.Helper()
	parsed, err := transcript.Parse(strings.NewReader(strings.Join(lines, "\n") + "\n"))
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestTranscriptText(t *testing.T) {
	long := strings.Repeat("ü", maxResultChars+10)
	got := transcriptText(parse(t,
		`{"type":"attachment","uuid":"s","attachment":{"type":"prompt_snapshot","systemPrompt":["SECRET-SYSTEM"]}}`,
		`{"type":"user","uuid":"u1","timestamp":"2026-05-04T09:30:00Z","message":{"content":[{"type":"text","text":"plant the beans"},{"type":"image","source":{"data":"IMAGE-DATA"}}]}}`,
		`{"type":"assistant","uuid":"a1","message":{"id":"m1","model":"claude-x","content":[{"type":"thinking","thinking":"SECRET-THOUGHT"}]}}`,
		`{"type":"assistant","uuid":"a2","message":{"id":"m1","model":"claude-x","content":[{"type":"text","text":"Digging."}]}}`,
		`{"type":"assistant","uuid":"a3","message":{"id":"m2","model":"claude-x","content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"ls beds"}}]}}`,
		`{"type":"user","uuid":"r1","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"north south"}]}}`,
		`{"type":"assistant","uuid":"a4","message":{"id":"m3","model":"claude-x","content":[{"type":"tool_use","id":"t2","name":"Agent","input":{}},{"type":"tool_use","id":"t3","name":"Read","input":{"file_path":"/w/log"}}]}}`,
		`{"type":"user","uuid":"r2","message":{"content":[{"type":"tool_result","tool_use_id":"t2","content":"`+long+`"}]},"toolUseResult":{"agentId":"x1"}}`,
		`{"type":"user","uuid":"meta","isMeta":true,"message":{"content":"SECRET-META"}}`,
		`{"type":"system","uuid":"sys","subtype":"informational","content":"SECRET-NOTICE"}`,
		`{"type":"user","uuid":"u2","message":{"content":"thanks"}}`,
	))
	want := "## User (2026-05-04 09:30 UTC)\n" +
		"plant the beans\n[image]\n" +
		"\n## Assistant\n" +
		"Digging.\n" +
		"[tool Bash: ls beds]\n[result] north south\n" +
		"[tool Agent]\n[result] " + strings.Repeat("ü", maxResultChars) + "…\n" +
		"[tool Read: /w/log]\n" +
		"\n## User\nthanks"
	if got != want {
		t.Errorf("text =\n%s\nwant\n%s", got, want)
	}

	if got := transcriptText(parse(t, `{"type":"system","uuid":"s","content":"only a notice"}`)); got != "" {
		t.Errorf("nothing said: %q", got)
	}
}

func TestTranscriptTextKeepsStartAndEnd(t *testing.T) {
	if s := strings.Repeat("é", maxTextChars); limit(s) != s {
		t.Error("a text of the limit was cut")
	}
	s := strings.Repeat("a", headChars) + strings.Repeat("é", 1234) + strings.Repeat("z", tailChars)
	want := strings.Repeat("a", headChars) + "\n[… 1234 characters omitted …]\n" + strings.Repeat("z", tailChars)
	if got := limit(s); got != want {
		t.Errorf("%d characters, want %d", utf8.RuneCountInString(got), utf8.RuneCountInString(want))
	}
}

func TestPrompt(t *testing.T) {
	var none config.Prompts
	blank := config.Prompts{Summary: "  ", Learnings: "\n", Suggest: " "}
	for _, p := range []config.Prompts{none, blank} {
		if instruction(p, KindSummary) != defaultSummary || instruction(p, KindLearnings) != defaultLearnings ||
			!strings.HasPrefix(suggestInstruction(p, nil, nil), defaultSuggest) {
			t.Errorf("no default for %+v", p)
		}
	}
	own := config.Prompts{Summary: "S", Learnings: "L", Suggest: "G"}
	if instruction(own, KindSummary) != "S" || instruction(own, KindLearnings) != "L" {
		t.Error("an override is not used")
	}
	if instruction(own, "other") != "" || instruction(own, "") != "" {
		t.Error("an unknown kind has an instruction")
	}

	var projects, tags []string
	for i := range 70 {
		projects = append(projects, fmt.Sprintf("p%d", i))
		tags = append(tags, fmt.Sprintf("t%d", i))
	}
	got := suggestInstruction(own, projects, tags)
	want := "G\nKnown projects: " + strings.Join(projects[:40], ", ") + "\nKnown tags: " + strings.Join(tags[:60], ", ")
	if got != want {
		t.Errorf("suggest = %q", got)
	}
	if got := suggestInstruction(own, nil, nil); got != "G\nKnown projects: (none)\nKnown tags: (none)" {
		t.Errorf("without names = %q", got)
	}

	first, _, _ := strings.Cut(prompt("do it", "text"), "\n")
	if first != transcript.InsightMarker {
		t.Errorf("first line = %q", first)
	}
}
