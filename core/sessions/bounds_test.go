package sessions

// Every string a transcript brings into a reply is bounded, not only the
// content of its blocks (docs/plan/02-architecture.md section 4.1).

import (
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

// routeID is what the app can address a message by (MESSAGE_ID of
// frontend/src/lib/router.ts).
var routeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,200}$`)

// huge is a string of 1 MiB that ends in end.
func huge(end string) string { return strings.Repeat("a", 1<<20) + end }

func TestNamesAndIDsAreBounded(t *testing.T) {
	e := newEnv(t)
	// Two bytes a character: a cut by bytes would split one.
	long := func(end string) string { return strings.Repeat("é", 1<<19) + end }
	assistant := func(uuid, parent, id, model string, blocks ...any) string {
		return line(t, map[string]any{
			"type": "assistant", "uuid": uuid, "parentUuid": parent, "cwd": "/" + long("cwd"), "gitBranch": long("branch"),
			"effort":  long("effort"),
			"message": map[string]any{"id": id, "model": model, "stop_reason": long("stop"), "content": blocks},
		})
	}
	e.write("big.jsonl",
		line(t, map[string]any{"type": "custom-title", "customTitle": long("title")}),
		line(t, map[string]any{"type": "user", "uuid": huge("-user"), "message": map[string]any{"content": "hello"}}),
		assistant(huge("-first"), huge("-user"), "m1", "one"+long("model"),
			map[string]any{"type": "tool_use", "id": huge("-call"), "name": long("name"), "input": map[string]any{"description": long("d"), "subagent_type": long("k")}},
			map[string]any{"type": long("block-type")}),
		line(t, map[string]any{"type": "user", "uuid": "r", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": huge("-call"), "content": "ok"}}}, "toolUseResult": map[string]any{"agentId": "x1"}}),
		assistant("a2", "r", "m2", "two"+long("model"), textBlock("done")),
		line(t, map[string]any{"type": "system", "uuid": "n", "subtype": long("subtype"), "level": long("level"), "content": "note"}),
		line(t, map[string]any{"type": "system", "uuid": "c", "subtype": "compact_boundary", "compactMetadata": map[string]any{"trigger": long("trigger")}}))
	e.write("big/subagents/agent-x1.jsonl", assistant(huge("-sub"), "", "s1", "sub"+long("model"),
		map[string]any{"type": "tool_use", "id": huge("-nested"), "name": long("name")}))

	// Far below one of the strings of the transcript.
	const most = 128 << 10
	check := func(name string, v any, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		// encode fails on text that is not UTF-8.
		got := encode(t, v)
		if len(got) > most {
			t.Errorf("%s: %d bytes", name, len(got))
		}
		if !utf8.ValidString(got) || strings.ContainsRune(got, utf8.RuneError) {
			t.Errorf("%s: a character was split", name)
		}
	}
	list, err := e.List(ctx)
	check("List", list, err)
	detail, err := e.Detail(ctx, "big.jsonl")
	check("Detail", detail, err)
	entries, err := e.Entries(ctx, "big.jsonl", 0, 0)
	check("Entries", entries, err)

	user, first := entries.Entries[0], entries.Entries[1]
	call := first.Message.Blocks[0]
	if call.Subagent == nil || call.Result == nil || call.Result.Text != "ok" {
		t.Fatalf("the call lost what its id leads to: result %v, sub-agent %v", call.Result != nil, call.Subagent != nil)
	}
	if first.ParentID != user.ID || call.Subagent.ToolUseID != call.ToolUseID {
		t.Error("one id is written in two ways")
	}
	for _, id := range []string{user.ID, first.ID, call.ToolUseID} {
		if !routeID.MatchString(id) {
			t.Errorf("an id of %d bytes cannot be addressed", len(id))
		}
	}
	message, err := e.Message(ctx, "big.jsonl", first.ID)
	check("Message", message, err)
	if !message.Found || message.Entry.ID != first.ID || message.Previous == nil || message.Previous.ID != user.ID {
		t.Errorf("Message: found %v", message.Found)
	}
	text, err := e.MessageText(ctx, "big.jsonl", user.ID, 0)
	check("MessageText", text, err)
	// The calls that give the whole of a block name it as a page does.
	full, err := e.ToolCall(ctx, "big.jsonl", call.ToolUseID)
	if err != nil || full.ToolUseID != call.ToolUseID || full.Name != call.Name || full.Result == nil {
		t.Fatalf("ToolCall: %v", err)
	}
	if block, err := e.Block(ctx, "big.jsonl", "", first.Index, 0); err != nil || block.ToolUseID != call.ToolUseID || block.Name != call.Name {
		t.Errorf("Block: %v", err)
	}
	sub, err := e.Subagent(ctx, "big.jsonl", call.ToolUseID, 0, 0)
	check("Subagent", sub, err)
	nested := sub.Entries[0].Message.Blocks[0]
	if _, err := e.ToolCall(ctx, "big.jsonl", nested.ToolUseID); err != nil {
		t.Errorf("a call of the sub-agent: %v", err)
	}

	runes := utf8.RuneCountInString
	m := first.Message
	for name, got := range map[string]struct {
		s    string
		want int
	}{
		"name": {call.Name, 200}, "block type": {m.Blocks[1].Type, 200}, "model": {m.Model, 200},
		"effort": {m.Effort, 200}, "stop reason": {m.StopReason, 200},
		"kind": {entries.Entries[5].Notification.Kind, 200}, "level": {entries.Entries[5].Notification.Level, 200},
		"trigger": {entries.Entries[6].Compaction.Trigger, 200},
		"title":   {detail.Title, 500}, "branch": {detail.Branch, 500},
		"cwd": {detail.Cwd, 4096}, "start cwd": {detail.StartCwd, 4096},
	} {
		if runes(got.s) != got.want {
			t.Errorf("%s: %d characters, want %d", name, runes(got.s), got.want)
		}
	}
	if change := entries.Entries[3].ModelChange; change == nil || runes(change.From) != 200 || runes(change.To) != 200 {
		t.Errorf("model change = %v", change != nil)
	}
}

func TestLongIDsStayApart(t *testing.T) {
	e := newEnv(t)
	uuids := []string{huge("1"), huge("2")}
	callIDs := []string{huge("3"), huge("4")}
	say := func(uuid, text string) string {
		return line(t, map[string]any{"type": "user", "uuid": uuid, "message": map[string]any{"content": text}})
	}
	result := func(uuid, id, text string) string {
		return line(t, map[string]any{"type": "user", "uuid": uuid, "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": id, "content": text}}}})
	}
	e.write("big.jsonl",
		say(uuids[0], "one"),
		// Written again after a compaction: still the same line.
		say(uuids[0], "one"),
		say(uuids[1], "two"),
		reply(t, "a", toolUse(callIDs[0], map[string]any{"command": "first"}), toolUse(callIDs[1], map[string]any{"command": "second"})),
		// In the other order: a result finds its call by the id alone.
		result("r2", callIDs[1], "second ran"),
		result("r1", callIDs[0], "first ran"))

	page, err := e.Entries(ctx, "big.jsonl", 0, 0)
	if err != nil || len(page.Entries) != 5 {
		t.Fatalf("%d entries, %v", len(page.Entries), err)
	}
	blocks := page.Entries[2].Message.Blocks
	if blocks[0].ToolUseID == blocks[1].ToolUseID {
		t.Fatal("two calls have one id")
	}
	for i, want := range []string{"first", "second"} {
		x := blocks[i]
		if x.Result == nil || x.Result.Text != want+" ran" {
			t.Errorf("%s: result %+v", want, x.Result)
		}
		got, err := e.ToolCall(ctx, "big.jsonl", x.ToolUseID)
		if err != nil || got.Hint != want || got.Result.Text != want+" ran" {
			t.Errorf("ToolCall of %s: %q, %v", want, got.Hint, err)
		}
	}
	for i, want := range []string{"one", "two"} {
		id := page.Entries[i].ID
		got, err := e.Message(ctx, "big.jsonl", id)
		if err != nil || !got.Found || got.Position != i+1 || got.Entry.Message.Blocks[0].Text != want {
			t.Errorf("Message of %q: found %v at %d, %v", want, got.Found, got.Position, err)
		}
		if x, err := e.MessageText(ctx, "big.jsonl", id, 0); err != nil || x.Text != want {
			t.Errorf("MessageText of %q: %q, %v", want, x.Text, err)
		}
	}

	// A short id that is written as a long one is shown stays an id of its own.
	shown := page.Entries[0].ID
	e.write("forged.jsonl", say(uuids[0], "one"), say(shown, "forged"))
	forged, err := e.Entries(ctx, "forged.jsonl", 0, 0)
	if err != nil || len(forged.Entries) != 2 || forged.Entries[0].ID == forged.Entries[1].ID {
		t.Errorf("forged id: %d entries, %v", len(forged.Entries), err)
	}

	// An id of the longest length that is kept is kept as it is.
	exact := strings.Repeat("b", 200)
	e.write("exact.jsonl", say(exact, "x"), say(exact+"b", "y"))
	kept, err := e.Entries(ctx, "exact.jsonl", 0, 0)
	if err != nil || kept.Entries[0].ID != exact || kept.Entries[1].ID == exact+"b" {
		t.Errorf("ids at the limit: %v", err)
	}
}

// Keys of arguments are never cut, so that two cannot become one: arguments
// they make too long are left out whole, as for any other reason.
func TestLongArgumentKeys(t *testing.T) {
	e := newEnv(t)
	apart := []string{strings.Repeat("k", 30000) + "1", strings.Repeat("k", 30000) + "2"}
	e.write("big.jsonl", reply(t, "a",
		toolUse("two", map[string]any{apart[0]: "first", apart[1]: "second"}),
		toolUse("one", map[string]any{huge("key"): "v"})))
	page, err := e.Entries(ctx, "big.jsonl", 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(encode(t, page)); n > 128<<10 {
		t.Errorf("%d bytes", n)
	}
	got := calls(page.Entries)
	two := got["two"]
	for _, want := range []string{`"` + apart[0] + `":"first"`, `"` + apart[1] + `":"second"`} {
		if !strings.Contains(string(two.Input), want) {
			t.Errorf("a value is gone from %d bytes", len(two.Input))
		}
	}
	if one := got["one"]; one.Input != nil || !one.InputTruncated {
		t.Errorf("a key of 1 MiB: %d bytes, truncated %v", len(one.Input), one.InputTruncated)
	}
	if input, err := e.ToolInput(ctx, "big.jsonl", "one"); err != nil || len(input) < 1<<20 {
		t.Errorf("ToolInput: %d bytes, %v", len(input), err)
	}
}

// The names a block shows count towards its entry: they are there even without
// room for content, so being many of them cannot pass the bound.
func TestNamesCountTowardsAnEntry(t *testing.T) {
	e := newEnv(t)
	// Characters of four bytes in a name, a hint and what names a sub-agent:
	// 5,000 bytes a call, so that 500 pass 1 MiB but not 4 MiB. The calls share
	// one id, and so each shows the one sub-agent.
	wide := strings.Repeat("\U0001F600", 500)
	blocks := make([]any, 500)
	for i := range blocks {
		blocks[i] = map[string]any{"type": "tool_use", "id": "t", "name": wide,
			"input": map[string]any{"command": wide, "description": wide, "subagent_type": wide}}
	}
	e.write("big.jsonl",
		reply(t, "a", append(blocks, textBlock("last"))...),
		line(t, map[string]any{"type": "user", "uuid": "r", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": "t", "content": "ok"}}}, "toolUseResult": map[string]any{"agentId": "x1"}}))
	e.write("big/subagents/agent-x1.jsonl", reply(t, "sa", textBlock("hi")))

	page, err := e.Entries(ctx, "big.jsonl", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := page.Entries[0].Message
	if n := len(encode(t, page)); n > maxEntryBytes+64<<10 {
		t.Errorf("entry: %d bytes", n)
	}
	if len(m.Blocks) == 0 || len(m.Blocks) >= 500 || len(m.Blocks)+m.OmittedBlocks != 501 {
		t.Fatalf("%d blocks, %d omitted", len(m.Blocks), m.OmittedBlocks)
	}
	if last := m.Blocks[len(m.Blocks)-1]; last.Name == "" || last.Subagent == nil {
		t.Errorf("a block listed lost its names: %d", last.Index)
	}
	// What was left out follows the last block listed.
	next := m.Blocks[len(m.Blocks)-1].Index + 1
	if x, err := e.Block(ctx, "big.jsonl", "", 0, next); err != nil || x.Index != next || x.ToolUseID != "t" {
		t.Errorf("Block(%d): %v", next, err)
	}

	// The page of one message has more room.
	got, err := e.Message(ctx, "big.jsonl", "a")
	if err != nil {
		t.Fatal(err)
	}
	if one := got.Entry.Message; len(one.Blocks) != 500 || one.OmittedBlocks != 1 {
		t.Errorf("message: %d blocks, %d omitted", len(one.Blocks), one.OmittedBlocks)
	}
}

func TestTLDRIsBounded(t *testing.T) {
	// One, two, three and four bytes a character: the cut counts characters and
	// never splits one.
	for _, char := range []string{"a", "é", "ệ", "🌱"} {
		for _, n := range []int{maxTLDRRunes - 1, maxTLDRRunes, maxTLDRRunes + 1, 1 << 18} {
			got := tldr("TL;DR: " + strings.Repeat(char, n) + "\nmore")
			if want := strings.Repeat(char, min(n, maxTLDRRunes)); got != want || !utf8.ValidString(got) {
				t.Errorf("%d times %q: %d characters, %d bytes", n, char, utf8.RuneCountInString(got), len(got))
			}
		}
	}

	// The row of the list, and the same row in a session's detail.
	e := fixtureEnv(t)
	e.exec(`INSERT INTO insights (session_id, kind, content, model, src_size, src_mod, created_at, suggest_state)
		VALUES (?, 'summary', ?, 'haiku', 0, 0, 0, 'dismissed')`, gardenID, "TL;DR: "+huge("end"))
	want := strings.Repeat("a", maxTLDRRunes)
	if r := e.row(garden); r.TLDR != want {
		t.Errorf("the list: %d bytes", len(r.TLDR))
	}
	detail, err := e.Detail(ctx, garden)
	if err != nil || detail.TLDR != want {
		t.Errorf("the detail: %d bytes, %v", len(detail.TLDR), err)
	}
}
