// Package devintest builds synthetic Devin CLI session databases for tests.
// The content is invented: no transcript of a real session is ever copied
// into the repository.
package devintest

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite" // the "sqlite" database/sql driver, pure Go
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

// DB is a synthetic Devin database in a temporary directory.
type DB struct {
	t    testing.TB
	path string
	db   *sql.DB
}

// New creates the database, with the schema of the Devin CLI.
func New(t testing.TB) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sessions.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return &DB{t: t, path: path, db: db}
}

// Path is the path of the database.
func (d *DB) Path() string { return d.path }

// Session is a row of the sessions table.
type Session struct {
	ID         string
	Title      string
	Cwd        string
	Model      string
	Created    int64 // Unix seconds
	LastActive int64 // Unix seconds
	MainChain  *int
	Hidden     int
}

// AddSession inserts a session.
func (d *DB) AddSession(s Session) {
	d.t.Helper()
	var main any
	if s.MainChain != nil {
		main = *s.MainChain
	}
	if _, err := d.db.Exec(`INSERT INTO sessions (id, working_directory, backend_type, model, agent_mode, created_at, last_activity_at, title, main_chain_id, hidden)
		VALUES (?, ?, 'windsurf', ?, 'bypass', ?, ?, ?, ?, ?)`, s.ID, s.Cwd, s.Model, s.Created, s.LastActive, s.Title, main, s.Hidden); err != nil {
		d.t.Fatal(err)
	}
}

// Message is one row of message_nodes.
type Message struct {
	Session   string
	Node      int
	Parent    *int
	Role      string
	Content   string
	MessageID string
	CreatedAt string // RFC3339 in the metadata of the chat message
	TopTime   int64  // Unix seconds, the column
	Thinking  string
	ToolCalls []ToolCall
	ToolID    string
	Meta      string
}

// ToolCall is a call of an assistant message.
type ToolCall struct {
	ID        string
	Name      string
	Arguments any
}

// AddMessage inserts a message.
func (d *DB) AddMessage(m Message) {
	d.t.Helper()
	if m.TopTime == 0 {
		m.TopTime = 1_800_000_000
	}
	meta := map[string]any{}
	if m.CreatedAt != "" {
		meta["created_at"] = m.CreatedAt
	}
	if m.Role == "assistant" {
		meta["generation_model"] = "swe-2-high"
		meta["metrics"] = map[string]any{"input_tokens": 1000, "output_tokens": 50, "cache_read_tokens": 200}
	}
	msg := map[string]any{"message_id": m.MessageID, "role": m.Role, "content": m.Content, "metadata": meta}
	if m.Thinking != "" {
		msg["thinking"] = map[string]any{"thinking": m.Thinking}
	}
	if len(m.ToolCalls) > 0 {
		calls := make([]map[string]any, len(m.ToolCalls))
		for i, c := range m.ToolCalls {
			calls[i] = map[string]any{"id": c.ID, "name": c.Name, "arguments": c.Arguments}
		}
		msg["tool_calls"] = calls
	}
	if m.ToolID != "" {
		msg["tool_call_id"] = m.ToolID
	}
	raw, err := json.Marshal(msg)
	if err != nil {
		d.t.Fatal(err)
	}
	var parent, metaCol any
	if m.Parent != nil {
		parent = *m.Parent
	}
	if m.Meta != "" {
		metaCol = m.Meta
	}
	if _, err := d.db.Exec(`INSERT INTO message_nodes (session_id, node_id, parent_node_id, chat_message, created_at, metadata)
		VALUES (?, ?, ?, ?, ?, ?)`, m.Session, m.Node, parent, string(raw), m.TopTime, metaCol); err != nil {
		d.t.Fatal(err)
	}
}

// Hidden reports the hidden flag of a session.
func (d *DB) Hidden(id string) int {
	d.t.Helper()
	var hidden int
	if err := d.db.QueryRow("SELECT hidden FROM sessions WHERE id = ?", id).Scan(&hidden); err != nil {
		d.t.Fatal(err)
	}
	return hidden
}

// One adds a small, invented conversation to the database: one user message,
// an assistant message that runs a command, and its result.
func (d *DB) One(id, title, cwd string, created, last int64) {
	d.t.Helper()
	zero := 0
	d.AddSession(Session{ID: id, Title: title, Cwd: cwd, Model: "swe-2-high", Created: created, LastActive: last, MainChain: ptr(3)})
	d.AddMessage(Message{Session: id, Node: 0, Role: "system", Content: "You are Devin, an interactive command line agent", MessageID: "m-sys", CreatedAt: "2026-01-01T00:00:00Z", Meta: `{"is_system_prefix":true}`})
	d.AddMessage(Message{Session: id, Node: 1, Parent: &zero, Role: "user", Content: "list the files", MessageID: "m-u1", CreatedAt: "2026-01-01T00:00:01Z"})
	d.AddMessage(Message{Session: id, Node: 2, Parent: ptr(1), Role: "assistant", Content: "running ls", MessageID: "m-a1", CreatedAt: "2026-01-01T00:00:02Z", Thinking: "look", ToolCalls: []ToolCall{{ID: "call-1", Name: "exec", Arguments: map[string]any{"command": "ls"}}}})
	d.AddMessage(Message{Session: id, Node: 3, Parent: ptr(2), Role: "tool", Content: "README.md", MessageID: "m-t1", CreatedAt: "2026-01-01T00:00:03Z", ToolID: "call-1"})
}

func ptr(n int) *int { return &n }
