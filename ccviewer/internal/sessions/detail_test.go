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
		full, err := e.ToolCall(ctx, "big.jsonl", id)
		if err != nil || full.Result == nil || *full.Result != want {
			t.Errorf("ToolCall(%s) = %v", id, err)
		}
	}
	// The message page cuts results too.
	message, err := e.Message(ctx, "big.jsonl", "a1")
	if err != nil {
		t.Fatal(err)
	}
	if r := calls([]Entry{*message.Entry})["t1"].Result; !r.Truncated || len([]rune(r.Text)) != 20000 {
		t.Errorf("message result: truncated %v, %d bytes", r.Truncated, len(r.Text))
	}
}

// line encodes one line of a transcript.
func line(t *testing.T, v map[string]any) string {
	t.Helper()
	data, err := jsonv1.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func reply(t *testing.T, uuid string, blocks ...any) string {
	return line(t, map[string]any{"type": "assistant", "uuid": uuid, "message": map[string]any{"id": uuid, "content": blocks}})
}

func toolUse(id string, input any) map[string]any {
	return map[string]any{"type": "tool_use", "id": id, "name": "Write", "input": input}
}

func textBlock(text string) map[string]any { return map[string]any{"type": "text", "text": text} }

func TestLongContentIsCut(t *testing.T) {
	e := newEnv(t)
	long, cut := strings.Repeat("é", 20001), strings.Repeat("é", 20000)
	many := make([]any, 30)
	for i := range many {
		many[i] = long
	}
	e.write("big.jsonl",
		line(t, map[string]any{"type": "attachment", "uuid": "s", "attachment": map[string]any{"type": "prompt_snapshot", "systemPrompt": []string{long}}}),
		reply(t, "a",
			map[string]any{"type": "thinking", "thinking": long},
			textBlock(long),
			textBlock(cut),
			toolUse("write", map[string]any{"file_path": "/x", "edits": []any{map[string]any{"new": long, "n": 12345678901234567}}}),
			toolUse("huge", map[string]any{"values": many}),
			map[string]any{"type": "tool_use", "id": "agent", "name": "Task", "input": map[string]any{"description": long, "prompt": "p"}}),
		line(t, map[string]any{"type": "user", "uuid": "r", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "agent", "content": "ok"}}}, "toolUseResult": map[string]any{"agentId": "x1"}}),
		line(t, map[string]any{"type": "system", "uuid": "n", "subtype": "informational", "content": long}),
		line(t, map[string]any{"type": "user", "uuid": "c", "isCompactSummary": true, "message": map[string]any{"content": long}}))
	e.write("big/subagents/agent-x1.jsonl", reply(t, "sa", textBlock(long)))

	page, err := e.Entries(ctx, "big.jsonl", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	encode(t, page)
	for _, c := range []struct {
		entry, block int
		truncated    bool
	}{{0, 0, true}, {1, 0, true}, {1, 1, true}, {1, 2, false}} {
		x := page.Entries[c.entry].Message.Blocks[c.block]
		if x.Index != c.block || x.Truncated != c.truncated || x.Text != cut {
			t.Errorf("block %d/%d: truncated %v, %d bytes", c.entry, c.block, x.Truncated, len(x.Text))
		}
		full, err := e.Block(ctx, "big.jsonl", "", c.entry, c.block)
		want := cut
		if c.truncated {
			want = long
		}
		if err != nil || full.Text != want || full.Truncated {
			t.Errorf("Block(%d, %d): %d bytes, %v", c.entry, c.block, len(full.Text), err)
		}
	}

	got := calls(page.Entries)
	write := got["write"]
	if want := `{"edits":[{"n":12345678901234567,"new":"` + cut + `"}],"file_path":"/x"}`; !write.InputTruncated || string(write.Input) != want {
		t.Errorf("write: truncated %v, %d bytes", write.InputTruncated, len(write.Input))
	}
	if huge := got["huge"]; !huge.InputTruncated || huge.Input != nil {
		t.Errorf("huge: truncated %v, %d bytes", huge.InputTruncated, len(huge.Input))
	}
	for id, size := range map[string]int{"write": 40000, "huge": 1200000} {
		full, err := e.ToolCall(ctx, "big.jsonl", id)
		if err != nil || full.InputTruncated || len(full.Input) < size {
			t.Errorf("ToolCall(%s): %d bytes, %v", id, len(full.Input), err)
		}
	}
	if a := got["agent"].Subagent; a == nil || len([]rune(a.Description)) != 500 {
		t.Errorf("sub-agent = %+v", a)
	}

	note, compaction := page.Entries[3], page.Entries[4]
	if !note.Truncated || note.Notification.Text != cut || !compaction.Truncated || compaction.Compaction.Summary != cut {
		t.Errorf("notification %v, compaction %v", note.Truncated, compaction.Truncated)
	}
	for _, i := range []int{3, 4} {
		// The shared session is not cut with the page.
		if full, err := e.Block(ctx, "big.jsonl", "", i, 0); err != nil || full.Text != long {
			t.Errorf("Block(%d, 0): %d bytes, %v", i, len(full.Text), err)
		}
	}

	// A sub-agent's entries are cut and addressed by its agent id.
	sub, err := e.Subagent(ctx, "big.jsonl", "agent", 0, 0)
	if err != nil || !sub.Entries[0].Message.Blocks[0].Truncated {
		t.Fatalf("sub-agent = %v", err)
	}
	if full, err := e.Block(ctx, "big.jsonl", "x1", 0, 0); err != nil || full.Text != long {
		t.Errorf("sub-agent block: %d bytes, %v", len(full.Text), err)
	}

	// The message page takes more text than a page of entries, and cuts
	// arguments and results the same way.
	message, err := e.Message(ctx, "big.jsonl", "a")
	if err != nil {
		t.Fatal(err)
	}
	encode(t, message)
	if x := message.Entry.Message.Blocks[1]; x.Truncated || x.Text != long {
		t.Errorf("message text: truncated %v, %d bytes", x.Truncated, len(x.Text))
	}
	paged := calls([]Entry{*message.Entry})
	for id, want := range got {
		if x := paged[id]; x.InputTruncated != want.InputTruncated || string(x.Input) != string(want.Input) || x.Hint != want.Hint {
			t.Errorf("message call %s: truncated %v, %d bytes", id, x.InputTruncated, len(x.Input))
		}
	}
	for id, size := range map[string]int{"write": 40000, "huge": 1200000, "agent": 40000} {
		full, err := e.ToolCall(ctx, "big.jsonl", id)
		input, inputErr := e.ToolInput(ctx, "big.jsonl", id)
		if err != nil || inputErr != nil || len(input) < size || string(input) != string(full.Input) {
			t.Errorf("ToolInput(%s): %d bytes, %v, %v", id, len(input), err, inputErr)
		}
	}
	for _, id := range []string{"none", ""} {
		if _, err := e.ToolInput(ctx, "big.jsonl", id); !errors.Is(err, ErrNotFound) {
			t.Errorf("ToolInput(%q) = %v", id, err)
		}
	}

	for _, c := range []struct {
		agent        string
		entry, block int
	}{{"", -1, 0}, {"", 5, 0}, {"", 1, -1}, {"", 1, 6}, {"", 2, 0}, {"", 3, 1}, {"none", 0, 0}, {"x1", 1, 0}} {
		if _, err := e.Block(ctx, "big.jsonl", c.agent, c.entry, c.block); !errors.Is(err, ErrNotFound) {
			t.Errorf("Block(%q, %d, %d) = %v", c.agent, c.entry, c.block, err)
		}
	}
}

func TestLargeEntriesAndPagesAreBounded(t *testing.T) {
	e := newEnv(t)
	full := strings.Repeat("x", 20000)
	var heavy, numerous []any
	for range 100 {
		heavy = append(heavy, textBlock(full))
	}
	for i := range 600 {
		numerous = append(numerous, textBlock(fmt.Sprint(i)))
	}
	e.write("one.jsonl", reply(t, "heavy", heavy...), reply(t, "numerous", numerous...))
	// 450 entries of 60,000 bytes each: 27 MB.
	var lines []string
	for i := range 450 {
		lines = append(lines, reply(t, fmt.Sprintf("m%d", i), textBlock(full), textBlock(full), textBlock(full)))
	}
	e.write("many.jsonl", lines...)
	e.write("many/subagents/agent-x1.jsonl", lines...)

	page, err := e.Entries(ctx, "one.jsonl", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Blocks without room are listed empty.
	blocks := page.Entries[0].Message.Blocks
	if len(blocks) != 100 || blocks[0].Text != full || blocks[99].Text != "" || !blocks[99].Truncated {
		t.Errorf("heavy: %d blocks, last %+v", len(blocks), blocks[len(blocks)-1].Truncated)
	}
	if n := len(encode(t, page.Entries[0])); n > maxEntryBytes+64<<10 {
		t.Errorf("heavy entry: %d bytes", n)
	}
	if m := page.Entries[1].Message; len(m.Blocks) != 500 || m.OmittedBlocks != 100 {
		t.Errorf("numerous: %d blocks, %d omitted", len(m.Blocks), m.OmittedBlocks)
	}
	if x, err := e.Block(ctx, "one.jsonl", "", 1, 599); err != nil || x.Text != "599" {
		t.Errorf("omitted block = %+v, %v", x, err)
	}

	// Following From and the number of entries reads every entry once, in
	// pages that end early.
	read := map[string]func(from int) (int, []Entry, error){
		"session": func(from int) (int, []Entry, error) {
			p, err := e.Entries(ctx, "many.jsonl", from, 0)
			return p.Total, p.Entries, err
		},
		"sub-agent": func(from int) (int, []Entry, error) {
			p, err := e.Subagent(ctx, "many.jsonl", "x1", from, 0)
			return p.Total, p.Entries, err
		},
	}
	for name, next := range read {
		from := 0
		for from < 450 {
			total, entries, err := next(from)
			if err != nil || total != 450 || len(entries) == 0 || len(entries) >= PageSize || entries[0].Index != from {
				t.Fatalf("%s from %d: %d entries of %d, %v", name, from, len(entries), total, err)
			}
			if n := len(encode(t, entries)); n > maxPageBytes+1<<10 {
				t.Errorf("%s from %d: %d bytes", name, from, n)
			}
			from += len(entries)
		}
		if from != 450 {
			t.Errorf("%s: read %d", name, from)
		}
	}
}

func TestLargeMessagesAreBounded(t *testing.T) {
	e := newEnv(t)
	long := strings.Repeat("x", 199000)
	// Lines with one message id are one message, whatever their number: 250
	// text blocks and a call, 50 MB.
	part := func(uuid, id string, block any) string {
		return line(t, map[string]any{"type": "assistant", "uuid": uuid, "message": map[string]any{"id": id, "content": []any{block}}})
	}
	var lines []string
	for i := range 250 {
		lines = append(lines, part(fmt.Sprintf("h%d", i), "heavy", textBlock(long)))
	}
	lines = append(lines,
		part("h250", "heavy", toolUse("late", map[string]any{"content": strings.Repeat("y", 20000)})),
		line(t, map[string]any{"type": "user", "uuid": "r", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "late", "content": "done"}}}}))
	for i := range 600 {
		lines = append(lines, part(fmt.Sprintf("n%d", i), "numerous", textBlock(fmt.Sprint(i))))
	}
	prompt := make([]string, 600)
	for i := range prompt {
		prompt[i] = fmt.Sprint(i)
	}
	lines = append(lines, line(t, map[string]any{"type": "attachment", "uuid": "s", "attachment": map[string]any{"type": "prompt_snapshot", "systemPrompt": prompt}}))
	e.write("big.jsonl", lines...)

	got, err := e.Message(ctx, "big.jsonl", "h0")
	if err != nil {
		t.Fatal(err)
	}
	if n := len(encode(t, got)); n > maxMessageBytes+64<<10 {
		t.Errorf("heavy message: %d bytes", n)
	}
	// Every block is listed; those without room are empty and say so.
	blocks := got.Entry.Message.Blocks
	if len(blocks) != 251 || blocks[0].Text != long || blocks[0].Truncated || blocks[249].Text != "" || !blocks[249].Truncated {
		t.Fatalf("heavy: %d blocks", len(blocks))
	}
	late := blocks[250]
	if late.ToolUseID != "late" || !late.InputTruncated || late.Input != nil || late.Result == nil || !late.Result.Truncated || late.Result.Text != "" {
		t.Errorf("call without room: %+v", late)
	}
	// What is empty is there for the asking, one block or call at a time.
	if x, err := e.MessageText(ctx, "big.jsonl", "h0", 249); err != nil || x.Text != long {
		t.Errorf("emptied block: %d bytes, %v", len(x.Text), err)
	}
	if c, err := e.ToolCall(ctx, "big.jsonl", "late"); err != nil || len(c.Input) < 20000 || c.Result == nil || c.Result.Text != "done" {
		t.Errorf("emptied call: %d bytes, %v", len(c.Input), err)
	}

	for _, id := range []string{"n0", "s"} {
		got, err := e.Message(ctx, "big.jsonl", id)
		if err != nil {
			t.Fatal(err)
		}
		m := got.Entry.Message
		if len(m.Blocks) != 500 || m.OmittedBlocks != 100 {
			t.Errorf("%s: %d blocks, %d omitted", id, len(m.Blocks), m.OmittedBlocks)
		}
		// An omitted block: its text by the message, the whole of it by the entry.
		if x, err := e.MessageText(ctx, "big.jsonl", id, 599); err != nil || x.Text != "599" {
			t.Errorf("%s: omitted text = %+v, %v", id, x, err)
		}
		if x, err := e.Block(ctx, "big.jsonl", "", got.Entry.Index, 599); err != nil || x.Text != "599" {
			t.Errorf("%s: omitted block = %+v, %v", id, x, err)
		}
	}
}

func TestMessageTextIsCut(t *testing.T) {
	e := newEnv(t)
	long, cut := strings.Repeat("é", 200001), strings.Repeat("é", 200000)
	e.write("big.jsonl",
		line(t, map[string]any{"type": "attachment", "uuid": "s", "attachment": map[string]any{"type": "prompt_snapshot", "systemPrompt": []string{"short", long}}}),
		reply(t, "a",
			map[string]any{"type": "thinking", "thinking": long},
			textBlock(cut),
			map[string]any{"type": "image"},
			toolUse("write", map[string]any{"file_path": "/x"}),
			textBlock(long)),
		line(t, map[string]any{"type": "user", "uuid": "r", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "write", "content": long}}}}))

	got, err := e.Message(ctx, "big.jsonl", "a")
	if err != nil {
		t.Fatal(err)
	}
	encode(t, got)
	blocks := got.Entry.Message.Blocks
	for _, c := range []struct {
		block     int
		truncated bool
	}{{0, true}, {1, false}, {4, true}} {
		if x := blocks[c.block]; x.Index != c.block || x.Truncated != c.truncated || x.Text != cut {
			t.Errorf("block %d: truncated %v, %d bytes", c.block, x.Truncated, len(x.Text))
		}
	}
	if r := blocks[3].Result; blocks[3].InputTruncated || r == nil || !r.Truncated || len([]rune(r.Text)) != 20000 {
		t.Errorf("call: %+v", blocks[3].InputTruncated)
	}

	// The whole of a text or thinking block, by its index; the shared session
	// was not cut with the page.
	for _, c := range []struct {
		block int
		kind  string
		runes int
	}{{0, "thinking", 200001}, {1, "text", 200000}, {4, "text", 200001}} {
		x, err := e.MessageText(ctx, "big.jsonl", "a", c.block)
		if err != nil || x.Index != c.block || x.Type != c.kind || len([]rune(x.Text)) != c.runes || x.Truncated {
			t.Errorf("MessageText(a, %d): %s of %d bytes, %v", c.block, x.Type, len(x.Text), err)
		}
		encode(t, x)
	}

	// A system prompt is a message too.
	prompt, err := e.Message(ctx, "big.jsonl", "s")
	if err != nil || prompt.Entry.Message.Blocks[0].Truncated || !prompt.Entry.Message.Blocks[1].Truncated {
		t.Fatalf("system prompt: %v", err)
	}
	if x, err := e.MessageText(ctx, "big.jsonl", "s", 1); err != nil || x.Text != long {
		t.Errorf("system prompt text: %d bytes, %v", len(x.Text), err)
	}

	// A tool result has no page, and so no text to ask for; an image and a tool
	// call are no text.
	for _, c := range []struct {
		id    string
		block int
	}{{"r", 0}, {"none", 0}, {"", 0}, {"a", -1}, {"a", 2}, {"a", 3}, {"a", 5}} {
		if _, err := e.MessageText(ctx, "big.jsonl", c.id, c.block); !errors.Is(err, ErrNotFound) {
			t.Errorf("MessageText(%q, %d) = %v", c.id, c.block, err)
		}
	}
	if _, err := e.MessageText(ctx, "../escape.jsonl", "a", 0); err == nil {
		t.Error("a file outside the root was read")
	}
}

func TestSubagentAndToolCall(t *testing.T) {
	e := fixtureEnv(t)
	got, err := e.Subagent(ctx, garden, "toolu_agent", 0, 0)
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
	if got.From != 0 || got.Total != len(got.Entries) {
		t.Errorf("page: from %d, total %d", got.From, got.Total)
	}
	second, err := e.Subagent(ctx, garden, "toolu_agent", 1, 1)
	if err != nil || second.From != 1 || second.Total != got.Total || len(second.Entries) != 1 || second.Entries[0].Index != 1 || len(second.Turns) != 1 {
		t.Errorf("second page = %+v, %v", second, err)
	}
	// An unlinked sub-agent is asked for by its agent id.
	unlinked, err := e.Subagent(ctx, garden, "bbb222", 0, 0)
	if err != nil || unlinked.Subagent.AgentID != "bbb222" || len(unlinked.Entries) == 0 {
		t.Errorf("unlinked = %+v, %v", unlinked, err)
	}
	for _, id := range []string{"toolu_bash", "aaa111", "", "none"} {
		if _, err := e.Subagent(ctx, garden, id, 0, 0); !errors.Is(err, ErrNotFound) {
			t.Errorf("Subagent(%q) = %v", id, err)
		}
	}

	// A call of the session, and one of a sub-agent.
	if c, err := e.ToolCall(ctx, garden, "toolu_bash"); err != nil || c.Result == nil || c.Result.Stderr != "warning: one bed is empty" || c.Input == nil {
		t.Errorf("bash = %+v, %v", c, err)
	}
	if c, err := e.ToolCall(ctx, garden, "toolu_nested"); err != nil || c.Result == nil {
		t.Errorf("nested call: %+v, %v", c, err)
	}
	if c, err := e.ToolCall(ctx, queued, "toolu_lost"); err != nil || c.Name != "Read" || c.Result != nil {
		t.Errorf("a call without a result = %+v, %v", c, err)
	}
	// An orphan result belongs to no call.
	for file, id := range map[string]string{queued: "toolu_unknown", garden: "none", seeds: ""} {
		if _, err := e.ToolCall(ctx, file, id); !errors.Is(err, ErrNotFound) {
			t.Errorf("ToolCall(%s, %q) = %v", file, id, err)
		}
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
