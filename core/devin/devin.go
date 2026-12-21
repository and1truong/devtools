// Package devin reads the local sessions of the Devin CLI, which live in one
// SQLite database (~/.local/share/devin/cli/sessions.db), and turns them into
// the normalized model of package transcript. The database is opened read-only,
// except to hide a session, which is what moving it to the Trash means here:
// the rows of a session are never deleted.
package devin

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" database/sql driver, pure Go

	"devtools/core/transcript"
)

// ErrNotFound reports a session that the database does not hold, or holds
// hidden.
var ErrNotFound = errors.New("not found")

// DB is the Devin CLI sessions database. Reads use a read-only connection;
// Hide uses its own read-write one, for the one change this package makes.
type DB struct {
	path string
	ro   *sql.DB
}

// Open returns the database at path. It does no I/O: the file may not exist,
// which reads treat as no sessions at all.
func Open(path string) *DB {
	db, err := sql.Open("sqlite", dsn(path, "ro"))
	if err != nil {
		// The driver is registered by the import above; only a malformed path
		// reaches this, and every query then fails the same way.
		return &DB{path: path}
	}
	return &DB{path: path, ro: db}
}

// Close closes the read-only connection.
func (d *DB) Close() error {
	if d.ro == nil {
		return nil
	}
	return d.ro.Close()
}

// Path returns the path of the database.
func (d *DB) Path() string { return d.path }

// dsn is the file URI of path with the mode and the settings every connection
// needs.
func dsn(path, mode string) string {
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") { // C:/… on Windows
		p = "/" + p
	}
	query := url.Values{
		"mode":    {mode},
		"_pragma": {"busy_timeout(5000)"},
	}
	return (&url.URL{Scheme: "file", Path: p, RawQuery: query.Encode()}).String()
}

func (d *DB) missing() bool {
	_, err := os.Stat(d.path)
	return errors.Is(err, fs.ErrNotExist)
}

func (d *DB) queryer() (*sql.DB, error) {
	if d.ro == nil {
		return nil, errors.New("the Devin sessions database is not open")
	}
	return d.ro, nil
}

// Info is what the sessions table says about one session.
type Info struct {
	ID             string
	Title          string
	Cwd            string
	Model          string
	CreatedAt      int64 // Unix seconds
	LastActivityAt int64 // Unix seconds
	Nodes          int64
	MaxRow         int64
}

// Sessions returns the sessions that are not hidden, the last active first.
// A database that does not exist gives no sessions and no error.
func (d *DB) Sessions(ctx context.Context) ([]Info, error) {
	if d.missing() {
		return nil, nil
	}
	q, err := d.queryer()
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, `
		SELECT s.id, coalesce(s.title, ''), coalesce(s.working_directory, ''), coalesce(s.model, ''),
		       s.created_at, s.last_activity_at,
		       (SELECT count(*) FROM message_nodes m WHERE m.session_id = s.id),
		       (SELECT coalesce(max(m.row_id), 0) FROM message_nodes m WHERE m.session_id = s.id)
		FROM sessions s
		WHERE s.hidden = 0
		ORDER BY s.last_activity_at DESC, s.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Info
	for rows.Next() {
		var i Info
		if err := rows.Scan(&i.ID, &i.Title, &i.Cwd, &i.Model, &i.CreatedAt, &i.LastActivityAt, &i.Nodes, &i.MaxRow); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// Exists reports whether the session with the id is there and not hidden.
func (d *DB) Exists(ctx context.Context, id string) (bool, error) {
	if d.missing() {
		return false, nil
	}
	q, err := d.queryer()
	if err != nil {
		return false, err
	}
	var one int
	err = q.QueryRowContext(ctx, "SELECT 1 FROM sessions WHERE id = ? AND hidden = 0", id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// Info returns the session with the id, or ErrNotFound when it is missing or
// hidden.
func (d *DB) Info(ctx context.Context, id string) (Info, error) {
	if d.missing() {
		return Info{}, ErrNotFound
	}
	q, err := d.queryer()
	if err != nil {
		return Info{}, err
	}
	var i Info
	err = q.QueryRowContext(ctx, `
		SELECT s.id, coalesce(s.title, ''), coalesce(s.working_directory, ''), coalesce(s.model, ''),
		       s.created_at, s.last_activity_at,
		       (SELECT count(*) FROM message_nodes m WHERE m.session_id = s.id),
		       (SELECT coalesce(max(m.row_id), 0) FROM message_nodes m WHERE m.session_id = s.id)
		FROM sessions s
		WHERE s.id = ? AND s.hidden = 0`, id).
		Scan(&i.ID, &i.Title, &i.Cwd, &i.Model, &i.CreatedAt, &i.LastActivityAt, &i.Nodes, &i.MaxRow)
	if errors.Is(err, sql.ErrNoRows) {
		return Info{}, ErrNotFound
	}
	return i, err
}

// Hide sets the hidden flag of the session, which is how the Devin CLI and
// this app stop listing it. Nothing is deleted. It is the one write made to the
// Devin database.
func (d *DB) Hide(ctx context.Context, id string) error {
	if d.missing() {
		return ErrNotFound
	}
	rw, err := sql.Open("sqlite", dsn(d.path, "rw"))
	if err != nil {
		return err
	}
	defer rw.Close()
	res, err := rw.ExecContext(ctx, "UPDATE sessions SET hidden = 1 WHERE id = ? AND hidden = 0", id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// node is one row of message_nodes.
type node struct {
	id        int
	parent    *int
	rowID     int64
	createdAt int64 // Unix seconds
	chat      chatMessage
	meta      nodeMeta
	bad       bool
}

type chatMessage struct {
	MessageID  string          `json:"message_id"`
	Role       string          `json:"role"`
	Content    string          `json:"content"`
	Thinking   *thinking       `json:"thinking"`
	ToolCalls  []toolCall      `json:"tool_calls"`
	ToolCallID string          `json:"tool_call_id"`
	Images     json.RawMessage `json:"images"`
	Metadata   chatMeta        `json:"metadata"`
}

type thinking struct {
	Thinking string `json:"thinking"`
}

type toolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

type chatMeta struct {
	IsUserInput     *bool  `json:"is_user_input"`
	CreatedAt       string `json:"created_at"`
	GenerationModel string `json:"generation_model"`
	FinishReason    string `json:"finish_reason"`
	RequestID       string `json:"request_id"`
	Metrics         *struct {
		InputTokens         int64 `json:"input_tokens"`
		OutputTokens        int64 `json:"output_tokens"`
		CacheReadTokens     int64 `json:"cache_read_tokens"`
		CacheCreationTokens int64 `json:"cache_creation_tokens"`
	} `json:"metrics"`
}

type nodeMeta struct {
	SummarizedFrom *int  `json:"summarized_from"`
	IsSystemPrefix *bool `json:"is_system_prefix"`
	Extensions     struct {
		Prior []int `json:"compact/prior_node_ids"`
	} `json:"extensions"`
}

// sessionRow is the sessions row of one session.
type sessionRow struct {
	ID          string
	Title       string
	Cwd         string
	Model       string
	CreatedAt   int64
	LastActive  int64
	MainChainID *int
}

// Load returns the session with the id, its sub-agents included. A session
// that is missing or hidden is ErrNotFound.
func (d *DB) Load(ctx context.Context, id string) (*transcript.Session, error) {
	if d.missing() {
		return nil, ErrNotFound
	}
	q, err := d.queryer()
	if err != nil {
		return nil, err
	}
	var row sessionRow
	err = q.QueryRowContext(ctx, `
		SELECT id, coalesce(title, ''), coalesce(working_directory, ''), coalesce(model, ''),
		       created_at, last_activity_at, main_chain_id
		FROM sessions WHERE id = ? AND hidden = 0`, id).
		Scan(&row.ID, &row.Title, &row.Cwd, &row.Model, &row.CreatedAt, &row.LastActive, &row.MainChainID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	nodes, err := d.nodes(ctx, q, id)
	if err != nil {
		return nil, err
	}
	if len(nodes) == 0 {
		main := transcript.Assemble(nil, transcript.SourceMeta{
			ID:          id,
			CustomTitle: row.Title,
			StartCwd:    row.Cwd,
			Cwd:         row.Cwd,
			Size:        0,
			ModTime:     time.Unix(row.LastActive, 0),
		})
		return transcript.NewSession(id, 0, time.Unix(row.LastActive, 0), main, nil), nil
	}
	failed, err := d.failedCalls(ctx, q, id)
	if err != nil {
		return nil, err
	}
	byID := make(map[int]*node, len(nodes))
	for _, n := range nodes {
		byID[n.id] = n
	}
	mainIDs := mainChain(nodes, byID, row.MainChainID)
	main := buildTranscript(nodes, byID, mainIDs, row, failed)

	var subagents []*transcript.Subagent
	heads, err := d.subagentHeads(ctx, q, id)
	if err != nil {
		return nil, err
	}
	for _, h := range heads {
		if _, ok := byID[h.chainNode]; !ok {
			continue
		}
		// A sub-agent chain has a root of its own in the sessions seen; should
		// one ever fork from the main chain, the main conversation is not part
		// of its transcript.
		ids := reachableOutside(byID, h.chainNode, mainIDs)
		t := buildTranscript(nodes, byID, ids, row, failed)
		subagents = append(subagents, &transcript.Subagent{AgentID: h.agentID, Transcript: t})
	}
	// The oldest first, as Load does for sub-agent files.
	slices.SortStableFunc(subagents, func(a, b *transcript.Subagent) int {
		return cmpInt64(firstTime(a.Transcript.Entries), firstTime(b.Transcript.Entries))
	})
	s := transcript.NewSession(id, int64(len(nodes)), time.Unix(row.LastActive, 0), main, subagents)
	// The call that ran a sub-agent names it: Devin's run_subagent takes a
	// profile and a title rather than the agent type and description of Claude
	// Code.
	for _, a := range s.Subagents {
		if a.ToolUseID == "" {
			continue
		}
		call := s.Main.Call(a.ToolUseID)
		if call == nil {
			continue
		}
		var input struct {
			Title   string `json:"title"`
			Profile string `json:"profile"`
		}
		if json.Unmarshal(call.Input, &input) == nil {
			a.AgentType, a.Description = input.Profile, input.Title
		}
	}
	return s, nil
}

func firstTime(entries []transcript.Entry) int64 {
	for i := range entries {
		if entries[i].Time > 0 {
			return entries[i].Time
		}
	}
	return 0
}

func cmpInt64(a, b int64) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

type subagentHead struct {
	agentID   string
	chainNode int
}

func (d *DB) subagentHeads(ctx context.Context, q *sql.DB, sessionID string) ([]subagentHead, error) {
	rows, err := q.QueryContext(ctx, "SELECT agent_id, chain_node_id FROM subagent_heads WHERE session_id = ?", sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []subagentHead
	for rows.Next() {
		var h subagentHead
		if err := rows.Scan(&h.agentID, &h.chainNode); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

func (d *DB) failedCalls(ctx context.Context, q *sql.DB, sessionID string) (map[string]bool, error) {
	rows, err := q.QueryContext(ctx, `SELECT tool_call_id, coalesce(json_extract(tool_call_update_json, '$.status'), '')
		FROM tool_call_state WHERE session_id = ?`, sessionID)
	if err != nil {
		// A schema without tool_call_state is not fatal: every result is then
		// taken as it came.
		return map[string]bool{}, nil
	}
	defer rows.Close()
	failed := map[string]bool{}
	for rows.Next() {
		var id, status string
		if err := rows.Scan(&id, &status); err != nil {
			return nil, err
		}
		if status == "failed" {
			failed[id] = true
		}
	}
	return failed, rows.Err()
}

func (d *DB) nodes(ctx context.Context, q *sql.DB, sessionID string) ([]*node, error) {
	rows, err := q.QueryContext(ctx, `SELECT node_id, parent_node_id, row_id, created_at, chat_message, metadata
		FROM message_nodes WHERE session_id = ? ORDER BY node_id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*node
	for rows.Next() {
		n := &node{}
		var parent sql.NullInt64
		var chat, meta sql.NullString
		if err := rows.Scan(&n.id, &parent, &n.rowID, &n.createdAt, &chat, &meta); err != nil {
			return nil, err
		}
		if parent.Valid {
			p := int(parent.Int64)
			n.parent = &p
		}
		if chat.Valid && chat.String != "" {
			if err := json.Unmarshal([]byte(chat.String), &n.chat); err != nil {
				n.bad = true
			}
		} else {
			n.bad = true
		}
		if meta.Valid && meta.String != "" && meta.String != "null" {
			_ = json.Unmarshal([]byte(meta.String), &n.meta)
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// mainChain returns the ids of the nodes that make up the conversation of the
// session: the chain that ends at main_chain_id (or, without one, the largest
// tree) together with the chains it was compacted from, which its nodes name
// in their metadata.
func mainChain(nodes []*node, byID map[int]*node, mainChainID *int) map[int]bool {
	if len(nodes) == 0 {
		return map[int]bool{}
	}
	tip := -1
	if mainChainID != nil {
		if _, ok := byID[*mainChainID]; ok {
			tip = *mainChainID
		}
	}
	if tip < 0 {
		// The largest tree, and its newest node.
		children := childrenOf(nodes)
		roots := rootsOf(nodes)
		best, bestSize := -1, -1
		for _, r := range roots {
			if size := subtreeSize(r, children); size > bestSize {
				best, bestSize = r, size
			}
		}
		for _, n := range nodes {
			if rootOf(n.id, byID) == best && n.id > tip {
				tip = n.id
			}
		}
		if tip < 0 {
			tip = best
		}
	}
	// The main chain goes on below main_chain_id while the session is live:
	// follow the newest child that goes on itself, a duplicate leaf aside.
	children := childrenOf(nodes)
	visited := map[int]bool{tip: true}
	for {
		kids := children[tip]
		if len(kids) == 0 {
			break
		}
		var going []int
		for _, k := range kids {
			if len(children[k]) > 0 {
				going = append(going, k)
			}
		}
		pool := kids
		if len(going) > 0 {
			pool = going
		}
		next := pool[0]
		for _, k := range pool[1:] {
			if k > next {
				next = k
			}
		}
		if visited[next] {
			break // a damaged parent link
		}
		visited[next] = true
		tip = next
	}
	return reachable(byID, tip)
}

// reachable returns the ids of the nodes that make up the chain ending at tip:
// its ancestors, and what any of them was compacted from. A damaged link that
// closes a cycle ends the walk.
func reachable(byID map[int]*node, tip int) map[int]bool {
	return reachableOutside(byID, tip, nil)
}

// reachableOutside is reachable without the nodes of exclude: a walk stops
// before one of them instead of taking it and its ancestors.
func reachableOutside(byID map[int]*node, tip int, exclude map[int]bool) map[int]bool {
	seen := map[int]bool{}
	stack := []int{tip}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[x] || exclude[x] {
			continue
		}
		n, ok := byID[x]
		if !ok {
			continue
		}
		// The chain from the root to x, and what it was compacted from.
		for y := n; y != nil; y = parentOf(y, byID) {
			if seen[y.id] || exclude[y.id] {
				break
			}
			seen[y.id] = true
			if y.meta.SummarizedFrom != nil {
				stack = append(stack, *y.meta.SummarizedFrom)
			}
			for _, prior := range y.meta.Extensions.Prior {
				stack = append(stack, prior)
			}
		}
	}
	return seen
}

func parentOf(n *node, byID map[int]*node) *node {
	if n.parent == nil {
		return nil
	}
	return byID[*n.parent]
}

func childrenOf(nodes []*node) map[int][]int {
	children := map[int][]int{}
	for _, n := range nodes {
		if n.parent != nil {
			children[*n.parent] = append(children[*n.parent], n.id)
		}
	}
	return children
}

func rootsOf(nodes []*node) []int {
	var roots []int
	for _, n := range nodes {
		if n.parent == nil {
			roots = append(roots, n.id)
		}
	}
	return roots
}

func rootOf(id int, byID map[int]*node) int {
	seen := map[int]bool{}
	n := byID[id]
	for n != nil {
		if seen[n.id] {
			return -1 // a damaged parent link that closes a cycle
		}
		seen[n.id] = true
		if n.parent == nil {
			return n.id
		}
		next := byID[*n.parent]
		if next == nil {
			return n.id
		}
		n = next
	}
	return -1
}

func subtreeSize(root int, children map[int][]int) int {
	size, stack := 0, []int{root}
	seen := map[int]bool{}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[x] {
			continue
		}
		seen[x] = true
		size++
		stack = append(stack, children[x]...)
	}
	return size
}

// message is one conversation message after duplicates were dropped.
type message struct {
	node *node
	time int64
}

// buildTranscript turns the nodes in ids into a transcript. A message copied
// into another branch by a compaction keeps its message_id and its time: it is
// one message, taken once.
func buildTranscript(nodes []*node, byID map[int]*node, ids map[int]bool, row sessionRow, failed map[string]bool) *transcript.Transcript {
	byMessage := map[string][]*node{}
	var order []string
	for _, n := range nodes {
		if !ids[n.id] || n.bad {
			continue
		}
		key := n.chat.MessageID
		if key == "" {
			key = fmt.Sprintf("node-%d", n.id)
		}
		if _, ok := byMessage[key]; !ok {
			order = append(order, key)
		}
		byMessage[key] = append(byMessage[key], n)
	}
	msgs := make([]message, 0, len(order))
	for _, key := range order {
		n := representative(byMessage[key])
		msgs = append(msgs, message{node: n, time: messageTime(n)})
	}
	slices.SortStableFunc(msgs, func(a, b message) int {
		if c := cmpInt64(a.time, b.time); c != 0 {
			return c
		}
		return cmpInt64(int64(a.node.id), int64(b.node.id))
	})

	entries := make([]transcript.Entry, 0, len(msgs))
	seenPrompts := map[string]bool{}
	lastModel := ""
	for _, m := range msgs {
		n := m.node
		c := &n.chat
		id := c.MessageID
		if id == "" {
			id = fmt.Sprintf("node-%d", n.id)
		}
		e := transcript.Entry{ID: id, Time: m.time}
		switch c.Role {
		case "system":
			text := strings.TrimSpace(c.Content)
			if n.meta.SummarizedFrom != nil || strings.HasPrefix(text, "You are continuing work from a previous conversation thread.") {
				e.Type = transcript.EntryCompaction
				e.Compaction = &transcript.Compaction{Summary: c.Content}
				entries = append(entries, e)
				continue
			}
			if isSystemPrompt(text, n.meta) {
				if seenPrompts[text] {
					continue
				}
				seenPrompts[text] = true
				e.Type = transcript.EntryMessage
				e.Message = &transcript.Message{Role: transcript.RoleSystemPrompt, Blocks: []transcript.Block{{Type: transcript.BlockText, Text: c.Content}}}
				entries = append(entries, e)
				continue
			}
			e.Type = transcript.EntryNotification
			e.Notification = &transcript.Notification{Kind: "system", Text: c.Content}
			entries = append(entries, e)
		case "user":
			blocks := []transcript.Block{}
			if c.Content != "" {
				blocks = append(blocks, transcript.Block{Type: transcript.BlockText, Text: c.Content})
			}
			if hasImages(c.Images) {
				blocks = append(blocks, transcript.Block{Type: transcript.BlockImage})
			}
			if len(blocks) == 0 {
				continue
			}
			e.Type = transcript.EntryMessage
			e.Message = &transcript.Message{Role: transcript.RoleUser, Blocks: blocks}
			entries = append(entries, e)
		case "assistant":
			model := c.Metadata.GenerationModel
			if model == "" {
				model = row.Model
			}
			if model != "" && lastModel != "" && model != lastModel {
				entries = append(entries, transcript.Entry{
					Type:        transcript.EntryModelChange,
					Time:        m.time,
					ModelChange: &transcript.ModelChange{From: lastModel, To: model},
				})
			}
			if model != "" {
				lastModel = model
			}
			blocks := []transcript.Block{}
			if c.Thinking != nil && c.Thinking.Thinking != "" {
				blocks = append(blocks, transcript.Block{Type: transcript.BlockThinking, Text: c.Thinking.Thinking})
			}
			if c.Content != "" {
				blocks = append(blocks, transcript.Block{Type: transcript.BlockText, Text: c.Content})
			}
			for _, tc := range c.ToolCalls {
				input := tc.Arguments
				if len(input) == 0 || string(input) == "null" {
					input = nil
				}
				blocks = append(blocks, transcript.Block{
					Type:      transcript.BlockToolUse,
					ToolUseID: tc.ID,
					Name:      tc.Name,
					Input:     input,
				})
			}
			if len(blocks) == 0 {
				continue
			}
			msg := &transcript.Message{
				Role:       transcript.RoleAssistant,
				Blocks:     blocks,
				Model:      model,
				StopReason: c.Metadata.FinishReason,
				APIID:      c.Metadata.RequestID,
			}
			if mt := c.Metadata.Metrics; mt != nil {
				msg.Usage = &transcript.Usage{
					Input:      mt.InputTokens,
					Output:     mt.OutputTokens,
					CacheRead:  mt.CacheReadTokens,
					CacheWrite: mt.CacheCreationTokens,
				}
			}
			e.Type = transcript.EntryMessage
			e.Message = msg
			entries = append(entries, e)
		case "tool":
			text := c.Content
			block := transcript.Block{Type: transcript.BlockToolResult, ToolUseID: c.ToolCallID, Text: text, IsError: failed[c.ToolCallID]}
			if agentID := subagentID(text); agentID != "" {
				block.AgentID = agentID
			}
			e.Type = transcript.EntryMessage
			e.Message = &transcript.Message{Role: transcript.RoleToolResult, Blocks: []transcript.Block{block}}
			entries = append(entries, e)
		}
	}
	meta := transcript.SourceMeta{
		ID:          row.ID,
		CustomTitle: row.Title,
		StartCwd:    row.Cwd,
		Cwd:         row.Cwd,
		Size:        int64(len(nodes)),
		ModTime:     time.Unix(row.LastActive, 0),
	}
	return transcript.Assemble(entries, meta)
}

func representative(nodes []*node) *node {
	best := nodes[0]
	for _, n := range nodes[1:] {
		if messageTime(n) < messageTime(best) || messageTime(n) == messageTime(best) && n.id < best.id {
			best = n
		}
	}
	return best
}

func messageTime(n *node) int64 {
	if n.chat.Metadata.CreatedAt != "" {
		if t, err := time.Parse(time.RFC3339Nano, n.chat.Metadata.CreatedAt); err == nil {
			return t.UnixMilli()
		}
	}
	return n.createdAt * 1000
}

func hasImages(raw json.RawMessage) bool {
	s := strings.TrimSpace(string(raw))
	return s != "" && s != "null" && s != "[]"
}

func isSystemPrompt(text string, meta nodeMeta) bool {
	if meta.IsSystemPrefix != nil && *meta.IsSystemPrefix {
		return true
	}
	for _, prefix := range []string{
		"You are Devin", "You are powered by", "Available subagent profiles",
		"Do your work through", "## Parallel tool calls", "## Mode:",
		"<system_info>", "<rules", "<available_skills>", "<planning_guidance>",
		"You are a subagent", "You are a Summarizer",
	} {
		if strings.HasPrefix(text, prefix) {
			return true
		}
	}
	return false
}

// subagentID returns the agent named by the result of a run_subagent call.
func subagentID(text string) string {
	const prefix = "Subagent agent_id="
	rest, ok := strings.CutPrefix(text, prefix)
	if !ok {
		return ""
	}
	end := strings.IndexAny(rest, " \n\t")
	if end < 0 {
		end = len(rest)
	}
	return rest[:end]
}
