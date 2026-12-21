package devin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"devtools/core/transcript"
)

const schema = `
CREATE TABLE sessions (
  id TEXT PRIMARY KEY,
  working_directory TEXT NOT NULL,
  backend_type TEXT NOT NULL,
  model TEXT NOT NULL,
  agent_mode TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  last_activity_at INTEGER NOT NULL,
  title TEXT,
  main_chain_id INTEGER,
  shell_last_seen_index INTEGER DEFAULT 0,
  cogs_json TEXT,
  workspace_dirs TEXT,
  hidden INTEGER NOT NULL DEFAULT 0,
  metadata TEXT
);
CREATE TABLE message_nodes (
  row_id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id TEXT NOT NULL,
  node_id INTEGER NOT NULL,
  parent_node_id INTEGER,
  chat_message TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  metadata TEXT,
  UNIQUE(session_id, node_id)
);
CREATE TABLE tool_call_state (
  session_id TEXT NOT NULL,
  tool_call_id TEXT NOT NULL,
  tool_call_json TEXT,
  tool_call_update_json TEXT,
  source_node_ids TEXT,
  PRIMARY KEY (session_id, tool_call_id)
);
CREATE TABLE subagent_heads (
  session_id TEXT NOT NULL,
  agent_id TEXT NOT NULL,
  chain_node_id INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  PRIMARY KEY (session_id, agent_id)
);
`

// fixture is a synthetic Devin database.
type fixture struct {
	t    *testing.T
	path string
	db   *sql.DB
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sessions.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &fixture{t: t, path: path, db: db}
}

func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(query, args...); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) session(id, title, cwd, model string, created, last int64, mainChain any, hidden int) {
	f.t.Helper()
	f.exec(`INSERT INTO sessions (id, working_directory, backend_type, model, agent_mode, created_at, last_activity_at, title, main_chain_id, hidden)
		VALUES (?, ?, 'windsurf', ?, 'bypass', ?, ?, ?, ?, ?)`, id, cwd, model, created, last, title, mainChain, hidden)
}

type nodeSpec struct {
	node     int
	parent   *int
	role     string
	content  string
	msgID    string
	created  string // RFC3339 in chat metadata
	topTime  int64  // top-level created_at, Unix seconds
	thinking string
	calls    []map[string]any
	toolID   string
	meta     string
}

func (f *fixture) node(sessionID string, n nodeSpec) {
	f.t.Helper()
	if n.topTime == 0 {
		n.topTime = 1_800_000_000
	}
	if n.msgID == "" {
		n.msgID = "msg-" + itoa(n.node)
	}
	msg := map[string]any{
		"message_id": n.msgID,
		"role":       n.role,
		"content":    n.content,
		"metadata":   map[string]any{},
	}
	meta := msg["metadata"].(map[string]any)
	if n.created != "" {
		meta["created_at"] = n.created
	}
	if n.role == "assistant" {
		meta["generation_model"] = "swe-2-high"
		meta["finish_reason"] = "tool_calls"
		meta["metrics"] = map[string]any{"input_tokens": 1000, "output_tokens": 50, "cache_read_tokens": 200}
	}
	if n.thinking != "" {
		msg["thinking"] = map[string]any{"thinking": n.thinking}
	}
	if len(n.calls) > 0 {
		msg["tool_calls"] = n.calls
	}
	if n.toolID != "" {
		msg["tool_call_id"] = n.toolID
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		f.t.Fatal(err)
	}
	var parent any
	if n.parent != nil {
		parent = *n.parent
	}
	var metaCol any
	if n.meta != "" {
		metaCol = n.meta
	}
	f.exec(`INSERT INTO message_nodes (session_id, node_id, parent_node_id, chat_message, created_at, metadata)
		VALUES (?, ?, ?, ?, ?, ?)`, sessionID, n.node, parent, string(raw), n.topTime, metaCol)
}

func itoa(n int) string {
	const digits = "0123456789"
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{digits[n%10]}, b...)
		n /= 10
	}
	return string(b)
}

func ptr(n int) *int { return &n }

func TestMissingDatabaseIsNoSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nope", "sessions.db")
	d := Open(path)
	defer d.Close()
	got, err := d.Sessions(context.Background())
	if err != nil || len(got) != 0 {
		t.Errorf("Sessions = %v, %v", got, err)
	}
	if _, err := d.Load(context.Background(), "any"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Load = %v", err)
	}
	if err := d.Hide(context.Background(), "any"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Hide = %v", err)
	}
}

func TestSessionsListsWhatIsNotHidden(t *testing.T) {
	f := newFixture(t)
	f.session("older", "First", "/work/one", "swe-2-high", 100, 200, nil, 0)
	f.session("newer", "", "/work/two", "swe-2-max", 150, 300, nil, 0)
	f.session("hidden", "Gone", "/work/three", "swe-2-max", 160, 400, nil, 1)
	f.node("newer", nodeSpec{node: 0, role: "user", content: "hello", created: "2026-01-01T00:00:00Z"})
	d := Open(f.path)
	defer d.Close()
	got, err := d.Sessions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].ID != "newer" || got[1].ID != "older" {
		t.Fatalf("sessions = %+v", got)
	}
	if got[0].Nodes != 1 || got[0].MaxRow == 0 || got[0].Cwd != "/work/two" || got[0].Model != "swe-2-max" {
		t.Errorf("info = %+v", got[0])
	}
	ok, err := d.Exists(context.Background(), "hidden")
	if err != nil || ok {
		t.Errorf("hidden exists = %v, %v", ok, err)
	}
}

func TestHideMarksHidden(t *testing.T) {
	f := newFixture(t)
	f.session("one", "One", "/w", "m", 100, 200, nil, 0)
	d := Open(f.path)
	defer d.Close()
	if err := d.Hide(context.Background(), "one"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Info(context.Background(), "one"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Info after Hide = %v", err)
	}
	if err := d.Hide(context.Background(), "one"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second Hide = %v", err)
	}
	var hidden int
	if err := f.db.QueryRow("SELECT hidden FROM sessions WHERE id = 'one'").Scan(&hidden); err != nil || hidden != 1 {
		t.Errorf("hidden = %d, %v", hidden, err)
	}
}

func TestLoadConversationAcrossCompaction(t *testing.T) {
	f := newFixture(t)
	f.session("s1", "A title", "/work/app", "swe-2-high", 1000, 2000, 14, 0)
	// The first branch.
	f.node("s1", nodeSpec{node: 0, role: "system", content: "You are Devin, an interactive command line agent", created: "2026-01-01T00:00:00Z", meta: `{"is_system_prefix":true}`})
	f.node("s1", nodeSpec{node: 1, parent: ptr(0), role: "system", content: "The session mode has changed: you are now in code mode", created: "2026-01-01T00:00:00Z"})
	f.node("s1", nodeSpec{node: 2, parent: ptr(1), role: "user", content: "hello", created: "2026-01-01T00:00:01Z"})
	call := map[string]any{"id": "call-1", "name": "exec", "arguments": map[string]any{"command": "ls"}}
	f.node("s1", nodeSpec{node: 3, parent: ptr(2), role: "assistant", content: "working", msgID: "m-a", created: "2026-01-01T00:00:02Z", thinking: "think", calls: []map[string]any{call}})
	// A duplicate leaf of the same assistant message.
	f.node("s1", nodeSpec{node: 4, parent: ptr(2), role: "assistant", content: "working", msgID: "m-a", created: "2026-01-01T00:00:02Z", thinking: "think", calls: []map[string]any{call}})
	f.node("s1", nodeSpec{node: 5, parent: ptr(3), role: "tool", content: "output", msgID: "m-t", created: "2026-01-01T00:00:03Z", toolID: "call-1"})
	// The branch made after a compaction, from the system prefix.
	f.node("s1", nodeSpec{node: 10, parent: ptr(0), role: "system", content: "You are Devin, an interactive command line agent", created: "2026-01-01T00:00:04Z", meta: `{"is_system_prefix":true}`})
	f.node("s1", nodeSpec{node: 11, parent: ptr(10), role: "system", content: "You are continuing work from a previous conversation thread. Summary.", created: "2026-01-01T00:00:05Z", meta: `{"summarized_from":5}`})
	f.node("s1", nodeSpec{node: 12, parent: ptr(11), role: "assistant", content: "working", msgID: "m-a", created: "2026-01-01T00:00:02Z", thinking: "think", calls: []map[string]any{call}, meta: `{"extensions":{"compact/prior_node_ids":[3]}}`})
	f.node("s1", nodeSpec{node: 13, parent: ptr(12), role: "tool", content: "output", msgID: "m-t", created: "2026-01-01T00:00:03Z", toolID: "call-1", meta: `{"extensions":{"compact/prior_node_ids":[5]}}`})
	f.node("s1", nodeSpec{node: 14, parent: ptr(13), role: "assistant", content: "done", msgID: "m-final", created: "2026-01-01T00:00:06Z"})
	// A side chain, as the summarizer runs it, that the main chain never names.
	f.node("s1", nodeSpec{node: 20, role: "system", content: "You are a Summarizer that summarizes conversations", created: "2026-01-01T00:00:04Z"})
	f.node("s1", nodeSpec{node: 21, parent: ptr(20), role: "user", content: "Conversation to summarize:", created: "2026-01-01T00:00:04Z"})

	d := Open(f.path)
	defer d.Close()
	s, err := d.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if s.ID != "s1" || s.Size != 13 {
		t.Errorf("session = id %q size %d", s.ID, s.Size)
	}
	entries := s.Main.Entries
	var kinds []string
	for _, e := range entries {
		switch {
		case e.Message != nil:
			kinds = append(kinds, string(e.Message.Role))
		case e.Compaction != nil:
			kinds = append(kinds, "compaction")
		case e.Notification != nil:
			kinds = append(kinds, "notification")
		case e.ModelChange != nil:
			kinds = append(kinds, "model")
		}
	}
	want := []string{"system-prompt", "notification", "user", "assistant", "tool-result", "compaction", "assistant"}
	if strings.Join(kinds, ",") != strings.Join(want, ",") {
		t.Errorf("entries = %v\nwant      %v", kinds, want)
	}
	// The duplicate assistant message and the copy in the compacted branch
	// are one entry, with its thinking and call.
	var assistant *transcript.Message
	for i := range entries {
		if m := entries[i].Message; m != nil && m.Role == transcript.RoleAssistant && len(m.Blocks) > 1 {
			assistant = m
		}
	}
	if assistant == nil || len(assistant.Blocks) != 3 {
		t.Fatalf("assistant = %+v", assistant)
	}
	if assistant.Blocks[0].Type != transcript.BlockThinking || assistant.Blocks[1].Type != transcript.BlockText || assistant.Blocks[2].Type != transcript.BlockToolUse {
		t.Errorf("blocks = %+v", assistant.Blocks)
	}
	if assistant.Blocks[2].ToolUseID != "call-1" || assistant.Blocks[2].Name != "exec" {
		t.Errorf("call = %+v", assistant.Blocks[2])
	}
	if s.Main.Call("call-1") == nil || s.Main.Result("call-1") == nil {
		t.Error("the call and its result are not paired")
	}
	// A compaction is inline, a system prompt is not.
	for _, e := range entries {
		if e.Compaction != nil && !e.Inline {
			t.Error("the compaction is not inline")
		}
		if e.Message != nil && e.Message.Role == transcript.RoleSystemPrompt && e.Inline {
			t.Error("the system prompt is inline")
		}
	}
	// The last activity comes from the sessions row, not from a message.
	if got := s.Summary(); got.Title != "A title" || got.Cwd != "/work/app" || got.Model != "swe-2-high" || got.Msgs != 3 {
		t.Errorf("summary = %+v", got)
	}
	if !s.Summary().UnknownPrice {
		t.Error("a Devin model is priced as known")
	}
}

func TestLoadSubagent(t *testing.T) {
	f := newFixture(t)
	f.session("s1", "", "/work/app", "swe-2-high", 1000, 2000, 3, 0)
	f.node("s1", nodeSpec{node: 0, role: "system", content: "You are Devin", created: "2026-01-01T00:00:00Z", meta: `{"is_system_prefix":true}`})
	f.node("s1", nodeSpec{node: 1, parent: ptr(0), role: "user", content: "go", created: "2026-01-01T00:00:01Z"})
	call := map[string]any{"id": "call-sub", "name": "run_subagent", "arguments": map[string]any{"title": "Look around", "profile": "subagent_explore", "task": "do it"}}
	f.node("s1", nodeSpec{node: 2, parent: ptr(1), role: "assistant", content: "", created: "2026-01-01T00:00:02Z", calls: []map[string]any{call}})
	f.node("s1", nodeSpec{node: 3, parent: ptr(2), role: "tool", content: "Subagent agent_id=abc123 completed successfully:\nDone", created: "2026-01-01T00:00:03Z", toolID: "call-sub"})
	// The sub-agent's own tree.
	f.node("s1", nodeSpec{node: 20, role: "system", content: "You are a subagent of Devin", created: "2026-01-01T00:00:01Z"})
	f.node("s1", nodeSpec{node: 21, parent: ptr(20), role: "user", content: "do it", created: "2026-01-01T00:00:01Z"})
	f.node("s1", nodeSpec{node: 22, parent: ptr(21), role: "assistant", content: "done", created: "2026-01-01T00:00:02Z"})
	f.exec(`INSERT INTO subagent_heads (session_id, agent_id, chain_node_id, updated_at) VALUES ('s1', 'abc123', 22, 1)`)

	d := Open(f.path)
	defer d.Close()
	s, err := d.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Subagents) != 1 {
		t.Fatalf("subagents = %+v", s.Subagents)
	}
	a := s.Subagents[0]
	if a.AgentID != "abc123" || a.ToolUseID != "call-sub" || a.ParentID != "" {
		t.Errorf("subagent = %+v", a)
	}
	if a.AgentType != "subagent_explore" || a.Description != "Look around" {
		t.Errorf("labels = %q %q", a.AgentType, a.Description)
	}
	if len(a.Transcript.Entries) != 3 {
		t.Errorf("subagent entries = %d", len(a.Transcript.Entries))
	}
	if s.Subagent("call-sub") != a || len(s.Unlinked()) != 0 {
		t.Error("the subagent is not linked to its call")
	}
}

func TestFailedToolCall(t *testing.T) {
	f := newFixture(t)
	f.session("s1", "", "/w", "m", 1000, 2000, 1, 0)
	f.node("s1", nodeSpec{node: 0, role: "assistant", content: "", created: "2026-01-01T00:00:00Z", calls: []map[string]any{{"id": "c1", "name": "exec", "arguments": map[string]any{"command": "false"}}}})
	f.node("s1", nodeSpec{node: 1, parent: ptr(0), role: "tool", content: "exit 1", created: "2026-01-01T00:00:01Z", toolID: "c1"})
	f.exec(`INSERT INTO tool_call_state (session_id, tool_call_id, tool_call_json, tool_call_update_json) VALUES ('s1', 'c1', '{}', '{"status":"failed"}')`)
	d := Open(f.path)
	defer d.Close()
	s, err := d.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	r := s.Main.Result("c1")
	if r == nil || !r.IsError {
		t.Errorf("result = %+v", r)
	}
}

func TestLoadMissingSession(t *testing.T) {
	f := newFixture(t)
	f.session("s1", "", "/w", "m", 1000, 2000, nil, 1)
	d := Open(f.path)
	defer d.Close()
	if _, err := d.Load(context.Background(), "s1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Load hidden = %v", err)
	}
	if _, err := d.Load(context.Background(), "nope"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Load missing = %v", err)
	}
	if _, err := os.Stat(f.path); err != nil {
		t.Fatal(err)
	}
}

func TestMainChainGoesOnBelowTheCommittedTip(t *testing.T) {
	f := newFixture(t)
	f.session("s1", "", "/w", "m", 1000, 2000, 2, 0)
	f.node("s1", nodeSpec{node: 0, role: "user", content: "hello", created: "2026-01-01T00:00:00Z"})
	f.node("s1", nodeSpec{node: 1, parent: ptr(0), role: "assistant", content: "one", created: "2026-01-01T00:00:01Z"})
	f.node("s1", nodeSpec{node: 2, parent: ptr(1), role: "user", content: "again", created: "2026-01-01T00:00:02Z"})
	// The live turn, after the last committed node.
	f.node("s1", nodeSpec{node: 3, parent: ptr(2), role: "assistant", content: "two", created: "2026-01-01T00:00:03Z"})
	// A duplicate leaf of the same message beside it.
	f.node("s1", nodeSpec{node: 4, parent: ptr(2), role: "assistant", content: "two", msgID: "msg-3", created: "2026-01-01T00:00:03Z"})
	f.node("s1", nodeSpec{node: 5, parent: ptr(3), role: "user", content: "last", created: "2026-01-01T00:00:04Z"})
	d := Open(f.path)
	defer d.Close()
	s, err := d.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	texts := []string{}
	for _, e := range s.Main.Entries {
		if e.Message != nil {
			texts = append(texts, e.Message.Text())
		}
	}
	if got := strings.Join(texts, "|"); got != "hello|one|again|two|last" {
		t.Errorf("messages = %q", got)
	}
}

func TestCyclicParentLinksDoNotHang(t *testing.T) {
	f := newFixture(t)
	f.session("s1", "", "/w", "m", 1000, 2000, nil, 0)
	f.node("s1", nodeSpec{node: 0, parent: ptr(1), role: "user", content: "a", created: "2026-01-01T00:00:00Z"})
	f.node("s1", nodeSpec{node: 1, parent: ptr(0), role: "assistant", content: "b", created: "2026-01-01T00:00:01Z"})
	d := Open(f.path)
	defer d.Close()
	type result struct {
		s   *transcript.Session
		err error
	}
	done := make(chan result, 1)
	go func() {
		s, err := d.Load(context.Background(), "s1")
		done <- result{s, err}
	}()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.s == nil || len(got.s.Main.Entries) != 2 {
			t.Errorf("session = %+v", got.s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Load did not return on a cycle of parent links")
	}
}

func TestSubagentChainDoesNotTakeTheMainConversation(t *testing.T) {
	f := newFixture(t)
	f.session("s1", "", "/work/app", "swe-2-high", 1000, 2000, 3, 0)
	f.node("s1", nodeSpec{node: 0, role: "system", content: "You are Devin", created: "2026-01-01T00:00:00Z", meta: `{"is_system_prefix":true}`})
	f.node("s1", nodeSpec{node: 1, parent: ptr(0), role: "user", content: "main hello", created: "2026-01-01T00:00:01Z"})
	call := map[string]any{"id": "call-sub", "name": "run_subagent", "arguments": map[string]any{"title": "t", "profile": "p", "task": "x"}}
	f.node("s1", nodeSpec{node: 2, parent: ptr(1), role: "assistant", content: "main answer", created: "2026-01-01T00:00:02Z", calls: []map[string]any{call}})
	f.node("s1", nodeSpec{node: 3, parent: ptr(2), role: "tool", content: "Subagent agent_id=abc123 completed successfully:\nDone", created: "2026-01-01T00:00:03Z", toolID: "call-sub"})
	// The sub-agent chain forks from the shared system prompt.
	f.node("s1", nodeSpec{node: 10, parent: ptr(0), role: "system", content: "You are a subagent of Devin", created: "2026-01-01T00:00:01Z"})
	f.node("s1", nodeSpec{node: 11, parent: ptr(10), role: "user", content: "sub task", created: "2026-01-01T00:00:01Z"})
	f.node("s1", nodeSpec{node: 12, parent: ptr(11), role: "assistant", content: "sub answer", created: "2026-01-01T00:00:02Z"})
	f.exec(`INSERT INTO subagent_heads (session_id, agent_id, chain_node_id, updated_at) VALUES ('s1', 'abc123', 12, 1)`)
	d := Open(f.path)
	defer d.Close()
	s, err := d.Load(context.Background(), "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Subagents) != 1 {
		t.Fatalf("subagents = %+v", s.Subagents)
	}
	a := s.Subagents[0]
	if len(a.Transcript.Entries) != 3 {
		t.Fatalf("subagent entries = %d, want 3", len(a.Transcript.Entries))
	}
	for _, e := range a.Transcript.Entries {
		if e.Message != nil && strings.Contains(e.Message.Text(), "main ") {
			t.Errorf("the subagent took a message of the main conversation: %q", e.Message.Text())
		}
	}
}
