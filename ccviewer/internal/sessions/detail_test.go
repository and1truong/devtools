package sessions

import (
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"ccviewer/internal/transcript"
)

// encode encodes a reply as the bindings do.
func encode(t *testing.T, v any) string {
	t.Helper()
	data, err := json.Marshal(v, jsonv1.FormatDurationAsNano(true), jsontext.EscapeForJS(true))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func calls(entries []Entry) map[string]Block {
	found := map[string]Block{}
	for _, e := range entries {
		if e.Message == nil {
			continue
		}
		for _, b := range e.Message.Blocks {
			if b.Type == transcript.BlockToolUse {
				found[b.ToolUseID] = b
			}
		}
	}
	return found
}

func TestDetail(t *testing.T) {
	e := fixtureEnv(t)
	if err := e.Rename(ctx, gardenID, "Herbs"); err != nil {
		t.Fatal(err)
	}
	d, err := e.Detail(ctx, garden)
	if err != nil {
		t.Fatal(err)
	}
	row := e.row(garden)
	if got, want := fmt.Sprintf("%+v", d.Row), fmt.Sprintf("%+v", row); got != want {
		t.Errorf("the overview differs from the list\n got %s\nwant %s", got, want)
	}
	if d.StartCwd != "/Users/demo/work/garden" || d.Branch != "main" || d.EntryCount != 19 || d.BadLines != 1 || d.UnreadableSubagents != 0 {
		t.Errorf("detail = %+v", d)
	}
	if d.Stats.ToolCalls != 3 || d.Stats.ToolErrors != 1 || len(d.Turns) != 3 || !d.Turns[0].Hot {
		t.Errorf("stats %+v, turns %+v", d.Stats, d.Turns)
	}
	if len(d.UserMessages) != 3 || d.UserMessages[0].ID != "a-u1" ||
		d.UserMessages[0].Preview != "Plan the watering schedule for the herb beds." {
		t.Errorf("user messages = %+v", d.UserMessages)
	}
	if len(d.Unlinked) != 1 || d.Unlinked[0].AgentID != "bbb222" || d.Unlinked[0].ToolUseID != "" {
		t.Errorf("unlinked = %+v", d.Unlinked)
	}
	encoded := encode(t, d)
	// The row's fields are the detail's own, as the generated client declares.
	if !strings.HasPrefix(encoded, `{"file":"`+garden+`"`) {
		t.Errorf("the row is nested: %s", encoded)
	}
	for _, want := range []string{`"costSub":`, `"entryCount":19`} {
		if !strings.Contains(encoded, want) {
			t.Errorf("%s is missing from %s", want, encoded)
		}
	}
}

func TestEntriesPages(t *testing.T) {
	e := newEnv(t)
	var lines []string
	for i := range 450 {
		lines = append(lines, fmt.Sprintf(`{"type":"user","uuid":"u%d","message":{"content":"message %d"}}`, i, i))
	}
	e.write("long.jsonl", lines...)
	for _, c := range []struct{ from, count, first, n int }{
		{0, 0, 0, 200}, {200, 200, 200, 200}, {400, 200, 400, 50}, {0, 1000, 0, 200},
		{10, 5, 10, 5}, {-3, -1, 0, 200}, {450, 0, 450, 0}, {9000, 0, 450, 0},
	} {
		got, err := e.Entries(ctx, "long.jsonl", c.from, c.count)
		if err != nil {
			t.Fatal(err)
		}
		if got.Total != 450 || got.From != c.first || len(got.Entries) != c.n || got.Entries == nil {
			t.Errorf("Entries(%d, %d): from %d, %d entries of %d", c.from, c.count, got.From, len(got.Entries), got.Total)
		}
		if c.n > 0 && (got.Entries[0].Index != c.first || got.Entries[0].ID != fmt.Sprintf("u%d", c.first) || !got.Entries[0].Inline) {
			t.Errorf("Entries(%d, %d): first = %+v", c.from, c.count, got.Entries[0])
		}
	}
}

func TestEntriesPairResultsWithCalls(t *testing.T) {
	e := fixtureEnv(t)
	// The result of the first call comes after the queued message; one page of
	// two entries holds the call but not the result entry.
	page, err := e.Entries(ctx, queued, 0, 2)
	if err != nil {
		t.Fatal(err)
	}
	slow := calls(page.Entries)["toolu_slow"]
	if slow.Hint != "run-sprinklers --all" || slow.Result == nil || slow.Result.IsError ||
		slow.Result.Stdout != "3 of 4 ran" || slow.Result.Truncated {
		t.Errorf("call = %+v, result %+v", slow, slow.Result)
	}
	if got := string(slow.Input); !strings.Contains(got, `"command":"run-sprinklers --all"`) {
		t.Errorf("input = %s", got)
	}

	all, err := e.Entries(ctx, queued, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if lost := calls(all.Entries)["toolu_lost"]; lost.Name != "Read" || lost.Result != nil {
		t.Errorf("a call without a result = %+v", lost)
	}
	// A tool result entry carries nothing to show on its own.
	for _, i := range []int{3, 5} {
		entry := all.Entries[i]
		if entry.Message.Role != transcript.RoleToolResult || entry.Inline || entry.Message.Blocks == nil || len(entry.Message.Blocks) != 0 {
			t.Errorf("entry %d = %+v", i, entry.Message)
		}
	}
	if note := all.Entries[6]; !note.Inline || note.Notification == nil || note.Notification.Kind != "api_error" {
		t.Errorf("api error = %+v", note)
	}
	if note := all.Entries[7]; note.Inline {
		t.Errorf("hook summary = %+v", note)
	}

	page, err = e.Entries(ctx, garden, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	agent := calls(page.Entries)["toolu_agent"]
	if agent.Subagent == nil || agent.Subagent.AgentID != "aaa111" || agent.Subagent.AgentType != "general-purpose" ||
		agent.Subagent.Description != "Check soil notes" || !near(agent.Subagent.Cost, 0.7) {
		t.Errorf("sub-agent = %+v", agent.Subagent)
	}
	if failed := calls(page.Entries)["toolu_read"]; failed.Result == nil || !failed.Result.IsError {
		t.Errorf("failed call = %+v", failed)
	}
	encode(t, page)
}

func TestLongResultsAreCut(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("é", 20001)
	exact := strings.Repeat("x", 20000)
	call := func(uuid, id string) string {
		return `{"type":"assistant","uuid":"` + uuid + `","message":{"id":"` + uuid + `","content":[{"type":"tool_use","id":"` + id + `","name":"Bash"}]}}`
	}
	result := func(uuid, id, text, stdout string) string {
		return `{"type":"user","uuid":"` + uuid + `","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","content":"` + text + `"}]},"toolUseResult":{"stdout":"` + stdout + `"}}`
	}
	e.write("big.jsonl",
		call("a1", "t1"), result("r1", "t1", long, ""),
		call("a2", "t2"), result("r2", "t2", exact, ""),
		call("a3", "t3"), result("r3", "t3", "short", long))
	page, err := e.Entries(ctx, "big.jsonl", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	got := calls(page.Entries)
	if r := got["t1"].Result; !r.Truncated || r.Text != strings.Repeat("é", 20000) {
		t.Errorf("long text: truncated %v, %d bytes", r.Truncated, len(r.Text))
	}
	if r := got["t2"].Result; r.Truncated || r.Text != exact {
		t.Errorf("text at the limit: truncated %v, %d bytes", r.Truncated, len(r.Text))
	}
	if r := got["t3"].Result; !r.Truncated || r.Text != "short" || len([]rune(r.Stdout)) != 20000 {
		t.Errorf("long stdout: truncated %v", r.Truncated)
	}
	// Cutting the page leaves the whole text for the one that asks.
	for id, want := range map[string]ToolResult{"t1": {Text: long}, "t3": {Text: "short", Stdout: long}} {
		full, err := e.ToolResult(ctx, "big.jsonl", id)
		if err != nil || full != want {
			t.Errorf("ToolResult(%s): %d and %d bytes, %v", id, len(full.Text), len(full.Stdout), err)
		}
	}
}

func TestSubagentAndToolResult(t *testing.T) {
	e := fixtureEnv(t)
	got, err := e.Subagent(ctx, garden, "toolu_agent")
	if err != nil {
		t.Fatal(err)
	}
	if got.Subagent.AgentID != "aaa111" || len(got.Entries) == 0 || len(got.Turns) != 1 {
		t.Fatalf("sub-agent = %+v", got)
	}
	nested := calls(got.Entries)["toolu_nested"]
	if nested.Subagent == nil || nested.Subagent.AgentID != "ccc333" || nested.Result == nil {
		t.Errorf("nested = %+v", nested)
	}
	encode(t, got)
	// An unlinked sub-agent is asked for by its agent id.
	unlinked, err := e.Subagent(ctx, garden, "bbb222")
	if err != nil || unlinked.Subagent.AgentID != "bbb222" || len(unlinked.Entries) == 0 {
		t.Errorf("unlinked = %+v, %v", unlinked, err)
	}
	for _, id := range []string{"toolu_bash", "aaa111", "", "none"} {
		if _, err := e.Subagent(ctx, garden, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("Subagent(%q) = %v", id, err)
		}
	}

	// A result of the session, and one of a sub-agent.
	if r, err := e.ToolResult(ctx, garden, "toolu_bash"); err != nil || r.Stderr != "warning: one bed is empty" {
		t.Errorf("bash = %+v, %v", r, err)
	}
	if _, err := e.ToolResult(ctx, garden, "toolu_nested"); err != nil {
		t.Errorf("nested result: %v", err)
	}
	for file, id := range map[string]string{queued: "toolu_lost", garden: "none", seeds: ""} {
		if _, err := e.ToolResult(ctx, file, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("ToolResult(%s, %q) = %v", file, id, err)
		}
	}
	// An orphan result belongs to no call.
	if _, err := e.ToolResult(ctx, queued, "toolu_unknown"); !errors.Is(err, ErrNotFound) {
		t.Errorf("orphan = %v", err)
	}
}

func TestMessage(t *testing.T) {
	e := fixtureEnv(t)
	if err := e.Rename(ctx, queuedID, "Sprinklers"); err != nil {
		t.Fatal(err)
	}
	got, err := e.Message(ctx, queued, "c-q1")
	if err != nil {
		t.Fatal(err)
	}
	// The tool results are not messages of the navigation.
	var nav []string
	for _, r := range got.Nav {
		nav = append(nav, r.ID)
	}
	if want := []string{"c-u1", "c-a1", "c-q1", "c-a2"}; !slices.Equal(nav, want) {
		t.Fatalf("nav = %v, want %v", nav, want)
	}
	if !got.Found || got.Position != 3 || got.Total != 4 || got.Name != "Sprinklers" || got.SessionID != queuedID ||
		got.Title != "Test the sprinklers." {
		t.Errorf("page = %+v", got)
	}
	if got.Entry == nil || got.Entry.ID != "c-q1" || got.Entry.Message.Blocks[0].Text != "Skip the broken one." {
		t.Errorf("entry = %+v", got.Entry)
	}
	// A reply of tool calls only has no preview.
	if p := got.Previous; p == nil || p.ID != "c-a1" || p.Preview != "" || p.Role != transcript.RoleAssistant {
		t.Errorf("previous = %+v", p)
	}
	if n := got.Next; n == nil || n.ID != "c-a2" || n.Preview != "Three ran. Checking the valve." || n.Time == 0 {
		t.Errorf("next = %+v", n)
	}
	if len(got.UserMessages) != 2 || got.UserMessages[1].ID != "c-q1" {
		t.Errorf("user messages = %+v", got.UserMessages)
	}
	encode(t, got)

	first, err := e.Message(ctx, queued, "c-u1")
	if err != nil || first.Previous != nil || first.Next == nil || first.Position != 1 {
		t.Errorf("first = %+v, %v", first, err)
	}
	last, err := e.Message(ctx, queued, "c-a2")
	if err != nil || last.Next != nil || last.Previous == nil || last.Position != 4 {
		t.Errorf("last = %+v, %v", last, err)
	}
	if lost := calls([]Entry{*last.Entry})["toolu_lost"]; lost.Result != nil {
		t.Errorf("call = %+v", lost)
	}
	// System prompts are messages too.
	prompt, err := e.Message(ctx, garden, "a-sys-1")
	if err != nil || !prompt.Found || prompt.Position != 1 || prompt.Entry.Message.Role != transcript.RoleSystemPrompt {
		t.Errorf("system prompt = %+v, %v", prompt, err)
	}
	// A tool result, a notification and an unknown id are not found.
	for _, id := range []string{"c-r1", "c-s1", "none", ""} {
		got, err := e.Message(ctx, queued, id)
		if err != nil || got.Found || got.Entry != nil || got.Position != 0 || got.Total != 4 || got.Name != "Sprinklers" {
			t.Errorf("Message(%q) = %+v, %v", id, got, err)
		}
	}
}

func TestPreviewsAreCut(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("é", 300)
	e.write("one.jsonl",
		`{"type":"user","uuid":"1","message":{"content":"`+long+`"}}`,
		`{"type":"user","uuid":"2","message":{"content":[{"type":"image"}]}}`)
	d, err := e.Detail(ctx, "one.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	if len([]rune(d.UserMessages[0].Preview)) != 140 || d.UserMessages[1].Preview != "[image]" {
		t.Errorf("user messages = %+v", d.UserMessages)
	}
	got, err := e.Message(ctx, "one.jsonl", "2")
	if err != nil || len([]rune(got.Previous.Preview)) != 160 {
		t.Errorf("previous = %+v, %v", got.Previous, err)
	}
}

// What a transcript may hold must not keep a reply from being sent.
func TestArgumentsTheEncoderRefuses(t *testing.T) {
	e := newEnv(t)
	inputs := map[string]string{
		"repeated": `{"command":"a","command":"b","big":12345678901234567890}`,
		"half":     `{"command":"cut \ud83d"}`,
		"bytes":    "{\"command\":\"\xff\"}",
		"fine":     `{"z":1,"a":2}`,
	}
	var lines []string
	for id, input := range inputs {
		lines = append(lines, `{"type":"assistant","uuid":"`+id+`","message":{"id":"`+id+`","content":[{"type":"tool_use","id":"`+id+`","name":"Bash","input":`+input+`}]}}`)
	}
	e.write("odd.jsonl", lines...)
	page, err := e.Entries(ctx, "odd.jsonl", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	encode(t, page)
	got := calls(page.Entries)
	for id, want := range map[string]string{
		"repeated": `{"big":12345678901234567890,"command":"b"}`,
		"half":     "{\"command\":\"cut �\"}",
		"bytes":    "{\"command\":\"�\"}",
		// Arguments that can be sent stay as written.
		"fine": `{"z":1,"a":2}`,
	} {
		if string(got[id].Input) != want {
			t.Errorf("%s = %s, want %s", id, got[id].Input, want)
		}
	}
}

func TestSessionsAreParsedOnce(t *testing.T) {
	e := fixtureEnv(t)
	open := func(file string) *transcript.Session {
		t.Helper()
		_, s, err := e.open(ctx, file)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	var wg sync.WaitGroup
	together := make([]*transcript.Session, 8)
	for i := range together {
		wg.Go(func() { _, together[i], _ = e.open(ctx, garden) })
	}
	wg.Wait()
	first := together[0]
	if first == nil || slices.ContainsFunc(together, func(s *transcript.Session) bool { return s != first }) {
		t.Error("calls made together did not share one session")
	}
	if open(garden) != first {
		t.Error("an unchanged session was parsed again")
	}
	e.write(project+"/"+gardenID+"/subagents/agent-new.jsonl", prompt("hi"))
	second := open(garden)
	if second == first || len(second.Subagents) != 4 {
		t.Error("a new sub-agent file did not reload the session")
	}
	e.write(garden, prompt("replaced"))
	if third := open(garden); third == second || len(third.Main.Entries) != 1 {
		t.Error("a changed file did not reload the session")
	}
	// Only a few sessions are kept.
	for i := range keptSessions + 3 {
		name := fmt.Sprintf("s%d.jsonl", i)
		e.write(name, prompt("hi"))
		open(name)
	}
	if n := len(e.loaded.items); n != keptSessions {
		t.Errorf("kept = %d", n)
	}
}

func TestFailedLoadIsNotKept(t *testing.T) {
	var c loadCache
	failing := errors.New("broken")
	if _, err := c.get("a", fileKey{}, func() (*transcript.Session, error) { return nil, failing }); !errors.Is(err, failing) {
		t.Errorf("error = %v", err)
	}
	func() {
		defer func() { recover() }()
		c.get("b", fileKey{}, func() (*transcript.Session, error) { panic("boom") })
	}()
	if len(c.items) != 0 {
		t.Errorf("kept = %d", len(c.items))
	}
}
