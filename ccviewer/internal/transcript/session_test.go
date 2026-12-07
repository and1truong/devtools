package transcript

import (
	"bytes"
	"errors"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ccviewer/internal/testenv"
)

const (
	gardenID = "11111111-1111-4111-8111-111111111111"
	seedsID  = "22222222-2222-4222-8222-222222222222"
	queuedID = "33333333-3333-4333-8333-333333333333"
	project  = "-Users-demo-work-garden"
)

// fixtures copies the synthetic sessions into an isolated sessions directory
// and returns it.
func fixtures(t *testing.T) string {
	t.Helper()
	dirs := testenv.Isolate(t)
	if err := os.CopyFS(dirs.Sessions, os.DirFS(filepath.Join("..", "..", "testdata", "sessions"))); err != nil {
		t.Fatal(err)
	}
	return dirs.Sessions
}

func load(t *testing.T, id string) *Session {
	t.Helper()
	s, err := Load(filepath.Join(fixtures(t), project, id+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// outline names each entry by its type and role or kind.
func outline(entries []Entry) []string {
	var names []string
	for _, e := range entries {
		switch e.Type {
		case EntryMessage:
			names = append(names, string(e.Message.Role))
		case EntryNotification:
			names = append(names, "note:"+e.Notification.Kind)
		default:
			names = append(names, string(e.Type))
		}
	}
	return names
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func ms(t *testing.T, timestamp string) int64 {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339, timestamp)
	if err != nil {
		t.Fatal(err)
	}
	return parsed.UnixMilli()
}

func TestEntries(t *testing.T) {
	s := load(t, gardenID)
	entries := s.Main.Entries
	want := []string{
		"system-prompt", "user", "assistant", "tool-result", "assistant", "tool-result",
		"assistant", "tool-result", "assistant", "note:turn_duration", "user", "model_change",
		"assistant", "compaction", "note:informational", "note:meta", "note:task_notification",
		"user", "assistant",
	}
	if got := outline(entries); !slices.Equal(got, want) {
		t.Fatalf("entries\n got %v\nwant %v", got, want)
	}
	if s.Main.BadLines != 1 {
		t.Errorf("bad lines = %d, want 1", s.Main.BadLines)
	}

	// Three lines with one message id are one message, its usage counted once.
	first := entries[2]
	if first.ID != "a-a1-think" || first.ParentID != "a-u1" || first.Message.APIID != "msg_1" {
		t.Errorf("merged message ids = %q %q %q", first.ID, first.ParentID, first.Message.APIID)
	}
	var types []string
	for _, b := range first.Message.Blocks {
		types = append(types, b.Type)
	}
	if !slices.Equal(types, []string{BlockThinking, BlockText, BlockToolUse}) {
		t.Errorf("merged blocks = %v", types)
	}
	if want := (Usage{Input: 1000, Output: 2000, CacheRead: 100000, CacheWrite: 20000, CacheWrite5m: 8000, CacheWrite1h: 12000}); *first.Message.Usage != want {
		t.Errorf("usage = %+v", *first.Message.Usage)
	}
	if !near(first.Message.Cost, 0.2) {
		t.Errorf("cost = %v, want 0.2", first.Message.Cost)
	}
	if first.Time != ms(t, "2026-03-02T10:00:05Z") || first.EndTime != ms(t, "2026-03-02T10:00:10Z") {
		t.Errorf("merged times = %d %d", first.Time, first.EndTime)
	}
	if first.Message.Effort != "high" || first.Message.StopReason != "tool_use" || first.Message.Model != "claude-opus-5-5" {
		t.Errorf("message = %+v", first.Message)
	}

	bash := entries[3].Message.Blocks[0]
	if bash.ToolUseID != "toolu_bash" || bash.IsError || bash.Stdout != "basil\nmint" || bash.Stderr != "warning: one bed is empty" {
		t.Errorf("bash result = %+v", bash)
	}
	failed := entries[5].Message.Blocks[0]
	if !failed.IsError || failed.Text != "File does not exist." || failed.Stdout != "" {
		t.Errorf("failed result = %+v", failed)
	}
	if agent := entries[7].Message.Blocks[0]; agent.AgentID != "aaa111" || agent.Text != "The soil drains fast." {
		t.Errorf("agent result = %+v", agent)
	}
	if photo := entries[10].Message; photo.Blocks[0].Type != BlockImage || photo.Blocks[0].Text != "" || photo.Text() != "Here is a photo of the mint." {
		t.Errorf("image message = %+v", photo)
	}
	if change := *entries[11].ModelChange; change != (ModelChange{From: "claude-opus-5-5", To: "claude-sonnet-5-5"}) {
		t.Errorf("model change = %+v", change)
	}
	compaction := *entries[13].Compaction
	if want := (Compaction{Summary: "Earlier: a watering plan for basil and mint.", Trigger: "auto", PreTokens: 150000, PostTokens: 9000}); compaction != want {
		t.Errorf("compaction = %+v", compaction)
	}
	if note := *entries[14].Notification; note.Level != "warning" || note.Text != "Disk space is low." {
		t.Errorf("notification = %+v", note)
	}
	if note := *entries[9].Notification; note.DurationMs != 131000 {
		t.Errorf("turn duration = %+v", note)
	}
	if last := entries[18].Message; !last.APIError || last.Cost != 0 || last.UnknownPrice {
		t.Errorf("synthetic message = %+v", last)
	}
}

func TestStats(t *testing.T) {
	got := load(t, gardenID).Main.Stats()
	if got.Messages != 9 || got.ToolCalls != 3 || got.ToolErrors != 1 || got.FailedRequests != 1 || got.ThinkingBlocks != 1 {
		t.Errorf("counts = %+v", got)
	}
	// Active: 10:00:00-10:02:11 and 10:20:00-10:22:05; the pause between them
	// is idle.
	if got.ActiveMs != (131+125)*1000 || got.WallMs != 1325*1000 {
		t.Errorf("active %d, wall %d", got.ActiveMs, got.WallMs)
	}
	if got.Started != ms(t, "2026-03-02T10:00:00Z") || got.LastActive != ms(t, "2026-03-02T10:22:05Z") {
		t.Errorf("started %d, last active %d", got.Started, got.LastActive)
	}
	if want := (Usage{Input: 1000, Output: 27000, CacheRead: 100000, CacheWrite: 20000, CacheWrite5m: 8000, CacheWrite1h: 12000}); got.Usage != want {
		t.Errorf("usage = %+v", got.Usage)
	}
	check := func(name string, got []Count, want ...Count) {
		t.Helper()
		if !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", name, got, want)
		}
	}
	check("tools", got.Tools, Count{"Agent", 1}, Count{"Bash", 1}, Count{"Read", 1})
	check("efforts", got.Efforts, Count{"high", 1}, Count{"medium", 1})
	check("stop reasons", got.StopReasons, Count{"tool_use", 3}, Count{"end_turn", 2}, Count{"stop_sequence", 1})
	check("events", got.Events,
		Count{"agent-name", 1}, Count{"compaction", 1}, Count{"informational", 1}, Count{"meta", 1},
		Count{"mode", 1}, Count{"permission-mode", 1}, Count{"task_notification", 1}, Count{"turn_duration", 1})
	if len(got.Models) != 2 || got.Models[0].Name != "claude-opus-5-5" || got.Models[0].Messages != 4 || got.Models[0].Switches != 1 ||
		got.Models[1].Name != "claude-sonnet-5-5" || got.Models[1].Switches != 1 || !near(got.Models[0].Cost, 0.5) {
		t.Errorf("models = %+v", got.Models)
	}
}

func TestSummary(t *testing.T) {
	s := load(t, gardenID)
	got := s.Summary()
	if !near(got.Cost, 1.302) || !near(got.CostSub, 0.702) {
		t.Errorf("cost = %v (sub %v), want 1.302 (0.702)", got.Cost, got.CostSub)
	}
	got.Cost, got.CostSub = 0, 0
	if got.Size == 0 || got.FileMod == 0 {
		t.Errorf("file state = %d %d", got.Size, got.FileMod)
	}
	got.Size, got.FileMod = 0, 0
	want := Summary{
		ID:          gardenID,
		Title:       "Herb watering",
		FirstPrompt: "Plan the watering schedule",
		Cwd:         "/Users/demo/work/garden/beds",
		Model:       "claude-opus-5-5",
		Msgs:        9,
		Started:     ms(t, "2026-03-02T10:00:00Z"),
		LastActive:  ms(t, "2026-03-02T10:22:05Z"),
		Subagents:   3,
	}
	if got != want {
		t.Errorf("summary\n got %+v\nwant %+v", got, want)
	}
	if s.Main.StartCwd != "/Users/demo/work/garden" || s.Main.Branch != "main" || s.Main.AITitle != "Watering plan" {
		t.Errorf("start cwd %q, branch %q, ai title %q", s.Main.StartCwd, s.Main.Branch, s.Main.AITitle)
	}
}

func TestSubagentsAndCosts(t *testing.T) {
	s := load(t, gardenID)
	var order []string
	for _, a := range s.Subagents {
		order = append(order, a.AgentID)
	}
	if !slices.Equal(order, []string{"aaa111", "ccc333", "bbb222"}) {
		t.Fatalf("sub-agents = %v", order)
	}
	linked := s.Subagent("toolu_agent")
	if linked == nil || linked.AgentID != "aaa111" || linked.ParentID != "" ||
		linked.AgentType != "general-purpose" || linked.Description != "Check soil notes" {
		t.Fatalf("linked = %+v", linked)
	}
	nested := s.Subagent("toolu_nested")
	if nested == nil || nested.AgentID != "ccc333" || nested.ParentID != "aaa111" || nested.AgentType != "Explore" {
		t.Fatalf("nested = %+v", nested)
	}
	unlinked := s.Unlinked()
	if len(unlinked) != 1 || unlinked[0].AgentID != "bbb222" {
		t.Fatalf("unlinked = %+v", unlinked)
	}
	if !near(linked.Cost, 0.5) || !near(linked.TotalCost, 0.7) || !near(nested.TotalCost, 0.2) || !near(unlinked[0].Cost, 0.002) {
		t.Errorf("costs: linked %v/%v, nested %v, unlinked %v", linked.Cost, linked.TotalCost, nested.TotalCost, unlinked[0].Cost)
	}
	// The recorded figure carries the sub-agents; they are not added twice.
	c := s.Costs
	if !near(c.Main, 0.6) || !near(c.Sub, 0.702) || !near(c.Recorded, 1.302) || !near(c.List, 1.302) || c.UnknownPrice {
		t.Errorf("costs = %+v", c)
	}
}

// Without a recorded figure, or with a lower one, the list figure is what the
// session and its sub-agents add up to.
func TestListCostAddsSubagents(t *testing.T) {
	reply := func(uuid string) string {
		return `{"type":"assistant","uuid":"` + uuid + `","message":{"id":"` + uuid + `","model":"claude-sonnet-5-5","content":[],"usage":{"output_tokens":100000}}}`
	}
	for name, recorded := range map[string]string{
		"no cost-state": "",
		"lower":         `{"type":"cost-state","totalCostUSD":0.5}`,
	} {
		dir := testenv.Isolate(t).Sessions
		write(t, filepath.Join(dir, "one.jsonl"), reply("main"), recorded)
		write(t, filepath.Join(dir, "one", "subagents", "agent-a.jsonl"), reply("sub"))
		s, err := Load(filepath.Join(dir, "one.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if got := s.Summary(); !near(got.Cost, 2) || !near(got.CostSub, 1) || !near(s.Costs.Main, 1) {
			t.Errorf("%s: %+v", name, s.Costs)
		}
	}
}

// A message typed while a tool runs puts the result after the turn that made
// the call.
func TestResultsArePairedByID(t *testing.T) {
	s := load(t, queuedID)
	entries := s.Main.Entries
	want := []string{
		"user", "assistant", "user", "tool-result", "assistant", "tool-result",
		"note:api_error", "note:stop_hook_summary", "note:informational",
	}
	if got := outline(entries); !slices.Equal(got, want) {
		t.Fatalf("entries\n got %v\nwant %v", got, want)
	}
	turns := s.Turns(s.Main)
	if len(turns) != 2 || turns[0].First != 1 || turns[0].Last != 1 || turns[1].User != 2 {
		t.Fatalf("turns = %+v", turns)
	}
	if call, result := s.Main.Call("toolu_slow"), s.Main.Result("toolu_slow"); call == nil || call.Name != "Bash" ||
		result == nil || result.Text != "3 of 4 ran" || result.Stdout != "3 of 4 ran" {
		t.Errorf("call %+v, result %+v", call, result)
	}
	if s.Main.Call("toolu_lost") == nil || s.Main.Result("toolu_lost") != nil {
		t.Error("a call without a result")
	}
	events := s.Main.Stats().Events
	if !slices.Contains(events, Count{"orphan tool result", 1}) {
		t.Errorf("events = %v", events)
	}
}

func TestInline(t *testing.T) {
	for id, want := range map[string]map[string]bool{
		queuedID: {
			"user": true, "assistant": true, "tool-result": false,
			"note:api_error": true, "note:stop_hook_summary": false, "note:informational": false,
		},
		gardenID: {
			"system-prompt": false, "user": true, "assistant": true, "tool-result": false,
			"model_change": true, "compaction": true, "note:turn_duration": false,
			// A warning shows whatever its kind.
			"note:informational": true, "note:meta": false, "note:task_notification": false,
		},
	} {
		entries := load(t, id).Main.Entries
		for i, name := range outline(entries) {
			if entries[i].Inline != want[name] {
				t.Errorf("%s: entry %d (%s) inline = %v", id[:1], i, name, entries[i].Inline)
			}
		}
	}
}

func TestTurns(t *testing.T) {
	s := load(t, gardenID)
	got := s.Turns(s.Main)
	if len(got) != 3 {
		t.Fatalf("turns = %+v", got)
	}
	// Tool results do not split a turn; the cost of the sub-agents, nested
	// ones included, makes this one hot.
	first := got[0]
	if first.User != 1 || first.First != 2 || first.Last != 8 || first.DurationMs != 130000 {
		t.Errorf("first turn = %+v", first)
	}
	if !near(first.Cost, 1.2) || !near(first.SubagentCost, 0.7) || !first.Hot {
		t.Errorf("first turn cost = %v (sub %v), hot %v", first.Cost, first.SubagentCost, first.Hot)
	}
	if want := (Usage{Input: 1000, Output: 17000, CacheRead: 100000, CacheWrite: 20000, CacheWrite5m: 8000, CacheWrite1h: 12000}); first.Usage != want {
		t.Errorf("first turn usage = %+v", first.Usage)
	}
	if got[1].User != 10 || got[1].First != 12 || got[1].Last != 12 || !near(got[1].Cost, 0.1) || got[1].Hot {
		t.Errorf("second turn = %+v", got[1])
	}
	if got[2].User != 17 || got[2].Cost != 0 {
		t.Errorf("third turn = %+v", got[2])
	}

	agent := s.Turns(s.Subagent("toolu_agent").Transcript)
	if len(agent) != 1 || !near(agent[0].Cost, 0.7) || !near(agent[0].SubagentCost, 0.2) {
		t.Errorf("sub-agent turns = %+v", agent)
	}
}

func TestHarnessLines(t *testing.T) {
	s := load(t, seedsID)
	entries := s.Main.Entries
	want := []string{
		"system-prompt", "user", "note:command_output", "user", "assistant", "user",
		"note:task_notification", "note:peer", "tool-result", "note:interrupted",
		"note:system_reminder", "note:host_event", "note:host_event", "compaction", "system-prompt",
		"model_change", "assistant",
	}
	// This also shows that lines replayed after a compaction, an unchanged
	// system prompt and unknown line types add nothing.
	if got := outline(entries); !slices.Equal(got, want) {
		t.Fatalf("entries\n got %v\nwant %v", got, want)
	}
	for i, text := range map[int]string{1: "/model sonnet", 3: "Sort the seed list.", 5: "Also include tomatoes."} {
		if got := entries[i].Message.Text(); got != text {
			t.Errorf("entry %d text = %q, want %q", i, got, text)
		}
	}
	first := entries[4].Message
	if len(first.Blocks) != 2 || !first.UnknownPrice || first.Cost != 0 {
		t.Errorf("message split around other lines = %+v", first)
	}
	if got := entries[8].Message.Blocks[0].Text; got != "Matches:\n[tool_reference Sorter]\n[image]" {
		t.Errorf("tool result = %q", got)
	}
	last := entries[16].Message
	if last.Blocks[0].Type != BlockThinking || last.Effort != "" || !near(last.Cost, 0.1) {
		t.Errorf("last message = %+v", last)
	}
	if s.Main.BadLines != 2 {
		t.Errorf("bad lines = %d, want 2", s.Main.BadLines)
	}
	if s.Main.Cwd != "/Users/demo/work/garden/.claude/worktrees/seeds" {
		t.Errorf("cwd = %q", s.Main.Cwd)
	}
	sum := s.Summary()
	if sum.Title != "Seed catalogue" || sum.FirstPrompt != "/model sonnet" || sum.Msgs != 5 || sum.Subagents != 0 {
		t.Errorf("summary = %+v", sum)
	}
	// Models used equally often: the later one is shown.
	if sum.Model != "claude-sonnet-5-5" {
		t.Errorf("model = %q", sum.Model)
	}
	if !near(sum.Cost, 2.5) || !sum.UnknownPrice || !near(s.Costs.Main, 0.1) {
		t.Errorf("cost %v, unknown %v, main %v", sum.Cost, sum.UnknownPrice, s.Costs.Main)
	}
	turns := s.Turns(s.Main)
	if len(turns) != 2 || turns[0].User != 3 || !turns[0].UnknownPrice || turns[1].User != 5 || turns[1].First != 16 {
		t.Errorf("turns = %+v", turns)
	}
}

// snapshot records every file below dir.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		var content []byte
		if !d.IsDir() {
			if content, err = os.ReadFile(path); err != nil {
				return err
			}
		}
		files[path] = info.Mode().String() + info.ModTime().String() + string(content)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func TestLoadChangesNothing(t *testing.T) {
	dir := fixtures(t)
	old := time.Date(2020, 1, 2, 3, 4, 5, 0, time.UTC)
	var paths []string
	filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		paths = append(paths, path)
		return err
	})
	// Read-only files and an old mtime: a write would fail or show.
	for _, path := range slices.Backward(paths) {
		if info, err := os.Stat(path); err != nil {
			t.Fatal(err)
		} else if !info.IsDir() {
			if err := os.Chmod(path, 0o400); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	before := snapshot(t, dir)
	for _, id := range []string{gardenID, seedsID} {
		s, err := Load(filepath.Join(dir, project, id+".jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		s.Summary()
		s.Turns(s.Main)
		if !s.ModTime.Equal(old) {
			t.Errorf("mod time = %v", s.ModTime)
		}
	}
	after := snapshot(t, dir)
	if len(after) != len(before) {
		t.Fatalf("%d files before, %d after", len(before), len(after))
	}
	for path, state := range before {
		if after[path] != state {
			t.Errorf("%s changed", path)
		}
	}
}

func write(t *testing.T, path string, lines ...string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestLoadRefusesWhatIsNotASession(t *testing.T) {
	dir := testenv.Isolate(t).Sessions
	if _, err := Load(filepath.Join(dir, "missing.jsonl")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("missing file: %v", err)
	}
	for _, name := range []string{"notes.txt", "a.b.jsonl", ".jsonl", strings.Repeat("a", 101) + ".jsonl"} {
		write(t, filepath.Join(dir, name), "{}")
		if _, err := Load(filepath.Join(dir, name)); err == nil || err.Error() != "not a session file" {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.jsonl"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "real.jsonl"), "{}")
	if err := os.Symlink(filepath.Join(dir, "real.jsonl"), filepath.Join(dir, "link.jsonl")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"folder.jsonl", "link.jsonl"} {
		if _, err := Load(filepath.Join(dir, name)); err == nil {
			t.Errorf("%s was loaded", name)
		}
	}
}

func TestSubagentLinksAreNotFollowed(t *testing.T) {
	dir := testenv.Isolate(t).Sessions
	outside := filepath.Join(t.TempDir(), "subagents")
	write(t, filepath.Join(outside, "agent-far.jsonl"), "{}")

	write(t, filepath.Join(dir, "one.jsonl"), "{}")
	write(t, filepath.Join(dir, "one", "subagents", "agent-near.jsonl"), "{}")
	write(t, filepath.Join(dir, "one", "subagents", "notes.jsonl"), "{}")
	if err := os.Symlink(filepath.Join(outside, "agent-far.jsonl"), filepath.Join(dir, "one", "subagents", "agent-far.jsonl")); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "two.jsonl"), "{}")
	if err := os.MkdirAll(filepath.Join(dir, "two"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "two", "subagents")); err != nil {
		t.Fatal(err)
	}

	for name, want := range map[string]int{"one": 1, "two": 0} {
		s, err := Load(filepath.Join(dir, name+".jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if len(s.Subagents) != want || s.UnreadableSubagents != 0 {
			t.Errorf("%s: %d sub-agents, %d unreadable", name, len(s.Subagents), s.UnreadableSubagents)
		}
	}
}

func TestAgentsNamingEachOther(t *testing.T) {
	dir := testenv.Isolate(t).Sessions
	line := func(uuid, agent, call string) string {
		return `{"type":"assistant","uuid":"` + uuid + `","message":{"id":"` + uuid + `","model":"claude-sonnet-5-5","content":[{"type":"tool_use","id":"` + call + `","name":"Agent"}],"usage":{"output_tokens":100000}}}` + "\n" +
			`{"type":"user","uuid":"r` + uuid + `","message":{"content":[{"type":"tool_result","tool_use_id":"` + call + `"}]},"toolUseResult":{"agentId":"` + agent + `"}}`
	}
	write(t, filepath.Join(dir, "loop.jsonl"), "{}")
	write(t, filepath.Join(dir, "loop", "subagents", "agent-x.jsonl"), line("x", "y", "to_y"), line("self", "x", "to_x_self"))
	write(t, filepath.Join(dir, "loop", "subagents", "agent-y.jsonl"), line("y", "x", "to_x"))
	s, err := Load(filepath.Join(dir, "loop.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if x := s.Subagent("to_x"); x == nil || !near(x.TotalCost, 3) || !near(s.Costs.Sub, 3) {
		t.Errorf("x = %+v, costs = %+v", x, s.Costs)
	}
	if s.Subagent("to_x_self") != nil {
		t.Error("an agent was attached to its own call")
	}
}

func TestSessionWithoutTimestampsOrTitle(t *testing.T) {
	dir := testenv.Isolate(t).Sessions
	long := strings.Repeat("é", 130)
	path := filepath.Join(dir, "bare.jsonl")
	write(t, path,
		`{"type":"user","uuid":"1","message":{"content":[{"type":"image"}]}}`,
		`{"type":"user","uuid":"2","message":{"content":"  `+long+`\nsecond line"}}`)
	s, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := s.Summary()
	if sum.Title != strings.Repeat("é", 120) {
		t.Errorf("title has %d runes: %q", len([]rune(sum.Title)), sum.Title)
	}
	if sum.Started != 0 || sum.LastActive != sum.FileMod || sum.FileMod == 0 {
		t.Errorf("times = %d %d %d", sum.Started, sum.LastActive, sum.FileMod)
	}
	if stats := s.Main.Stats(); stats.ActiveMs != 0 || stats.WallMs != 0 {
		t.Errorf("activity = %d %d", stats.ActiveMs, stats.WallMs)
	}

	empty := filepath.Join(dir, "empty.jsonl")
	write(t, empty)
	s, err = Load(empty)
	if err != nil {
		t.Fatal(err)
	}
	if sum := s.Summary(); sum.Title != "" || sum.Msgs != 0 || sum.Cost != 0 {
		t.Errorf("empty summary = %+v", sum)
	}
	if turns := s.Turns(s.Main); turns == nil || s.Main.Entries == nil {
		t.Errorf("turns %#v and entries %#v must encode as arrays", turns, s.Main.Entries)
	}
}

func TestParseIgnoresTrailingCarriageReturns(t *testing.T) {
	got, err := Parse(bytes.NewReader([]byte("{\"type\":\"ai-title\",\"aiTitle\":\"CRLF\"}\r\n\r\n")))
	if err != nil {
		t.Fatal(err)
	}
	if got.AITitle != "CRLF" || got.BadLines != 0 {
		t.Errorf("title %q, bad %d", got.AITitle, got.BadLines)
	}
}

func TestHint(t *testing.T) {
	long := strings.Repeat("é", 130)
	for input, want := range map[string]string{
		`{"description":"List beds","command":"  ls beds\nrm nothing"}`: "ls beds",
		`{"path":"/a","pattern":"mint"}`:                                "mint",
		`{"prompt":"long text","description":"Check soil"}`:             "Check soil",
		`{"command":"","file_path":"/a/b"}`:                             "/a/b",
		`{"file_path":7}`:                                               "",
		`{"other":"x"}`:                                                 "",
		`[1]`:                                                           "",
		``:                                                              "",
		`{"query":"` + long + `"}`:                                      strings.Repeat("é", 120),
	} {
		if got := Hint([]byte(input)); got != want {
			t.Errorf("%s = %q, want %q", input, got, want)
		}
	}
}
