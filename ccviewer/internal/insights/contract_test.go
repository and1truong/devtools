package insights

import (
	"fmt"
	"regexp"
	"strconv"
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

var omittedMark = regexp.MustCompile(`\n\[… (\d+) characters omitted …\]\n`)

// cut applies limit to a text that is too long and returns what is kept of its
// start and its end, checking that the three parts account for every character.
func cut(t *testing.T, s string) (head, tail string) {
	t.Helper()
	got := limit(s)
	marks := omittedMark.FindAllStringSubmatchIndex(got, -1)
	if len(marks) != 1 {
		t.Fatalf("%d marks in %d bytes", len(marks), len(got))
	}
	head, tail = got[:marks[0][0]], got[marks[0][1]:]
	if !utf8.ValidString(got) {
		t.Error("a character was cut apart")
	}
	if !strings.HasPrefix(s, head) || !strings.HasSuffix(s, tail) {
		t.Fatal("the parts are not the start and the end")
	}
	n, err := strconv.Atoi(got[marks[0][2]:marks[0][3]])
	if err != nil || n != utf8.RuneCountInString(s[len(head):len(s)-len(tail)]) {
		t.Errorf("%d characters said to be omitted, %v", n, err)
	}
	if len(head) > headBytes || len(tail) > tailBytes {
		t.Errorf("kept %d and %d bytes", len(head), len(tail))
	}
	return head, tail
}

func TestTranscriptTextCapIsInBytes(t *testing.T) {
	if maxTextBytes != 450_000 || headBytes != 75_000 || tailBytes != 375_000 {
		t.Errorf("caps = %d, %d, %d", maxTextBytes, headBytes, tailBytes)
	}
	if s := strings.Repeat("a", maxTextBytes); limit(s) != s {
		t.Error("a text of the limit was cut")
	}
	// Far fewer characters than bytes: it is the bytes that count.
	if s := strings.Repeat("ệ", maxTextBytes/3); limit(s) != s {
		t.Error("a Vietnamese text of the limit was cut")
	}
	cut(t, strings.Repeat("ệ", maxTextBytes/3+1))

	for name, line := range map[string]string{
		"English":    "The gardener waters the beans every single morning.\n",
		"Vietnamese": "Người làm vườn tưới đậu mỗi buổi sáng sớm.\n",
	} {
		s := strings.Repeat(line, 2*maxTextBytes/len(line))
		head, tail := cut(t, s)
		// Whole lines on both sides, and no more than a line short of the caps.
		whole := strings.TrimSuffix(line, "\n")
		if !strings.HasSuffix(head, "\n"+whole) || !strings.HasPrefix(tail, line) {
			t.Errorf("%s: a line was cut: …%q and %q…", name, head[len(head)-20:], tail[:20])
		}
		if len(head) < headBytes-len(line) || len(tail) < tailBytes-len(line) {
			t.Errorf("%s: kept %d and %d bytes", name, len(head), len(tail))
		}
	}

	// A break right at a cut moves nothing.
	exact := strings.Repeat("a", headBytes) + "\n" + strings.Repeat("m", maxTextBytes) + "\n" + strings.Repeat("z", tailBytes)
	if head, tail := cut(t, exact); len(head) != headBytes || len(tail) != tailBytes {
		t.Errorf("kept %d and %d bytes", len(head), len(tail))
	}

	// Without a line break near, the cuts fall between characters.
	for _, shift := range []string{"", "a", "ab"} {
		head, tail := cut(t, shift+strings.Repeat("ệ", maxTextBytes/2)+shift)
		if len(head) < headBytes-utf8.UTFMax || len(tail) < tailBytes-utf8.UTFMax {
			t.Errorf("shifted by %d: kept %d and %d bytes", len(shift), len(head), len(tail))
		}
	}
	// A break far from a cut does not cost what lies between.
	head, tail := cut(t, "title\n"+strings.Repeat("x", maxTextBytes)+"\nend")
	if len(head) != headBytes || len(tail) != tailBytes {
		t.Errorf("one long line: kept %d and %d bytes", len(head), len(tail))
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
