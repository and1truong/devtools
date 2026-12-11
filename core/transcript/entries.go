package transcript

import (
	"bytes"
	"cmp"
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// EntryType is the kind of a normalized record (spec README line 13).
type EntryType string

// The entry types.
const (
	EntryMessage      EntryType = "message"
	EntryModelChange  EntryType = "model_change"
	EntryCompaction   EntryType = "compaction"
	EntryNotification EntryType = "notification"
)

// Role is the role of a message entry.
type Role string

// The message roles.
const (
	RoleUser         Role = "user"
	RoleAssistant    Role = "assistant"
	RoleSystemPrompt Role = "system-prompt"
	RoleToolResult   Role = "tool-result"
)

// The block types a message is made of. Other types the transcript may hold are
// kept by name, without content.
const (
	BlockText       = "text"
	BlockThinking   = "thinking"
	BlockImage      = "image"
	BlockToolUse    = "tool_use"
	BlockToolResult = "tool_result"
)

// The notification kinds made from lines that are not system lines. A system
// line keeps its subtype as the kind.
const (
	NotifyMeta             = "meta"
	NotifyTaskNotification = "task_notification"
	NotifyPeer             = "peer"
	NotifyCoordinator      = "coordinator"
	NotifySystemReminder   = "system_reminder"
	NotifyInterrupted      = "interrupted"
	NotifyCommandOutput    = "command_output"
	NotifyHostEvent        = "host_event"
)

// syntheticModel marks a message that Claude Code wrote itself.
const syntheticModel = "<synthetic>"

// Entry is one normalized record of a transcript. Exactly the field matching
// Type is set.
type Entry struct {
	Type EntryType `json:"type"`
	// ID is the uuid of the line; it addresses a message in a URL. A model
	// change has none. One too long is held in another form (see boundID), as
	// ParentID and the id of a tool call are.
	ID       string `json:"id,omitempty"`
	ParentID string `json:"parentId,omitempty"`
	// Time is in Unix milliseconds, 0 when unknown. EndTime is the time of the
	// last line of an assistant message.
	Time    int64 `json:"time,omitempty"`
	EndTime int64 `json:"endTime,omitempty"`
	// Inline marks what the conversation shows by default
	// (docs/plan/03-gap-decisions.md G5): user and assistant messages, model
	// changes, compactions, API errors, and notifications of level warning or
	// error.
	Inline bool `json:"inline"`

	Message      *Message      `json:"message,omitempty"`
	ModelChange  *ModelChange  `json:"modelChange,omitempty"`
	Compaction   *Compaction   `json:"compaction,omitempty"`
	Notification *Notification `json:"notification,omitempty"`
}

// end returns the latest time of the entry.
func (e *Entry) end() int64 { return max(e.Time, e.EndTime) }

func (e *Entry) isRole(r Role) bool { return e.Message != nil && e.Message.Role == r }

func (e *Entry) inline() bool {
	switch e.Type {
	case EntryMessage:
		return e.isRole(RoleUser) || e.isRole(RoleAssistant)
	case EntryNotification:
		n := e.Notification
		return n.Kind == "api_error" || n.Level == "warning" || n.Level == "error"
	}
	return true
}

// Message is a message entry. The fields after Blocks are those of an
// assistant message.
type Message struct {
	Role   Role    `json:"role"`
	Blocks []Block `json:"blocks"`

	APIID      string `json:"apiId,omitempty"`
	Model      string `json:"model,omitempty"`
	Effort     string `json:"effort,omitempty"`
	StopReason string `json:"stopReason,omitempty"`
	Usage      *Usage `json:"usage,omitempty"`
	// Cost is in USD. It is 0 with UnknownPrice set when the model is not in
	// the price table.
	Cost         float64 `json:"cost,omitempty"`
	UnknownPrice bool    `json:"unknownPrice,omitempty"`
	// APIError marks a failed request.
	APIError bool `json:"apiError,omitempty"`
}

// Text returns the text blocks of the message, joined.
func (m *Message) Text() string { return blockText(m.Blocks) }

// Block is one content block.
type Block struct {
	Type string `json:"type"`
	// Text of a text or thinking block, or the content of a tool result.
	Text      string          `json:"text,omitempty"`
	ToolUseID string          `json:"toolUseId,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	// The rest belongs to a tool result: Stdout and Stderr are those of a
	// shell command, AgentID names the sub-agent the call ran.
	IsError bool   `json:"isError,omitempty"`
	Stdout  string `json:"stdout,omitempty"`
	Stderr  string `json:"stderr,omitempty"`
	AgentID string `json:"agentId,omitempty"`
}

// ModelChange marks an assistant model that differs from the one before it.
type ModelChange struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// Compaction marks the point where the context was compacted.
type Compaction struct {
	Summary    string `json:"summary,omitempty"`
	Trigger    string `json:"trigger,omitempty"`
	PreTokens  int64  `json:"preTokens,omitempty"`
	PostTokens int64  `json:"postTokens,omitempty"`
}

// Notification is anything the harness added to the conversation.
type Notification struct {
	Kind  string `json:"kind"`
	Level string `json:"level,omitempty"`
	Text  string `json:"text,omitempty"`
	// DurationMs is set on a turn_duration line.
	DurationMs int64 `json:"durationMs,omitempty"`
}

type rawBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text"`
	Thinking  string          `json:"thinking"`
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	ToolUseID string          `json:"tool_use_id"`
	ToolName  string          `json:"tool_name"`
	IsError   bool            `json:"is_error"`
	Input     json.RawMessage `json:"input"`
	Content   json.RawMessage `json:"content"`
}

type rawMessage struct {
	ID         string          `json:"id"`
	Model      string          `json:"model"`
	StopReason string          `json:"stop_reason"`
	Content    json.RawMessage `json:"content"`
	Usage      *rawUsage       `json:"usage"`
}

type rawUsage struct {
	Input         int64 `json:"input_tokens"`
	Output        int64 `json:"output_tokens"`
	CacheRead     int64 `json:"cache_read_input_tokens"`
	CacheCreation int64 `json:"cache_creation_input_tokens"`
	Breakdown     struct {
		Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
		Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
	} `json:"cache_creation"`
}

func (r *rawUsage) usage() Usage {
	u := Usage{
		Input:        r.Input,
		Output:       r.Output,
		CacheRead:    r.CacheRead,
		CacheWrite5m: r.Breakdown.Ephemeral5m,
		CacheWrite1h: r.Breakdown.Ephemeral1h,
	}
	u.CacheWrite = max(r.CacheCreation, u.CacheWrite5m+u.CacheWrite1h)
	return u
}

type rawOrigin struct {
	Kind string `json:"kind"`
}

type rawAttachment struct {
	Type         string          `json:"type"`
	Prompt       json.RawMessage `json:"prompt"`
	CommandMode  string          `json:"commandMode"`
	IsMeta       bool            `json:"isMeta"`
	Origin       rawOrigin       `json:"origin"`
	SystemPrompt []string        `json:"systemPrompt"`
}

// builder turns lines into entries.
type builder struct {
	t *Transcript
	// seen holds the uuids already read: Claude Code writes some lines again
	// after a compaction.
	seen map[string]bool
	// messages maps an API message id to its entry, because one message is
	// written as one line per content block.
	messages     map[string]int
	model        string // of the last assistant message that had a real one
	systemPrompt []string
	compaction   int // entry still waiting for its summary, or -1
}

func newBuilder() *builder {
	return &builder{
		t:          &Transcript{Entries: []Entry{}, LineEvents: map[string]int{}},
		seen:       map[string]bool{},
		messages:   map[string]int{},
		compaction: -1,
	}
}

func (b *builder) line(data []byte) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return
	}
	var l rawLine
	if data[0] != '{' || decode(data, &l) != nil {
		b.t.BadLines++
		return
	}
	l.UUID, l.ParentUUID = boundID(l.UUID), boundID(l.ParentUUID)
	switch l.Type {
	case "user", "assistant", "system", "attachment":
		if l.UUID != "" {
			if b.seen[l.UUID] {
				return
			}
			b.seen[l.UUID] = true
		}
		if l.Cwd != "" {
			cwd := cut(l.Cwd, maxPathRunes)
			if b.t.StartCwd == "" {
				b.t.StartCwd = cwd
			}
			b.t.Cwd = cwd
		}
		if l.GitBranch != "" {
			b.t.Branch = cut(l.GitBranch, maxTitleRunes)
		}
	}
	e := Entry{ID: l.UUID, ParentID: l.ParentUUID, Time: millis(l.Timestamp)}
	switch l.Type {
	case "user":
		b.user(e, &l)
	case "assistant":
		b.assistant(e, &l)
	case "system":
		b.system(e, &l)
	case "attachment":
		b.attachment(e, &l)
	case "custom-title":
		b.t.CustomTitle = cut(l.CustomTitle, maxTitleRunes)
	case "ai-title":
		b.t.AITitle = cut(l.AITitle, maxTitleRunes)
	case "cost-state":
		if l.TotalCostUSD != nil {
			b.t.RecordedCost = *l.TotalCostUSD
		}
	case "permission-mode", "mode", "agent-name":
		b.t.LineEvents[l.Type]++
	}
}

func millis(timestamp string) int64 {
	t, err := time.Parse(time.RFC3339Nano, timestamp)
	if err != nil {
		return 0
	}
	return t.UnixMilli()
}

func (b *builder) add(e Entry) { b.t.Entries = append(b.t.Entries, e) }

func (b *builder) message(e Entry, role Role, blocks []Block) {
	e.Type = EntryMessage
	if blocks == nil {
		blocks = []Block{} // a JSON array, never null (spec 01 line 21)
	}
	e.Message = &Message{Role: role, Blocks: blocks}
	b.add(e)
}

func (b *builder) notify(e Entry, n Notification) {
	e.Type = EntryNotification
	e.Notification = &n
	b.add(e)
}

func (b *builder) user(e Entry, l *rawLine) {
	var m rawMessage
	decode(l.Message, &m)
	blocks := contentBlocks(m.Content)
	if l.IsCompactSummary {
		b.compactSummary(e, blockText(blocks))
		return
	}
	if len(blocks) == 0 {
		return
	}
	if !slices.ContainsFunc(blocks, func(x Block) bool { return x.Type != BlockToolResult }) {
		annotate(blocks, l.ToolUseResult)
		b.message(e, RoleToolResult, blocks)
		return
	}
	var origin rawOrigin
	decode(l.Origin, &origin)
	// The app hosting Claude Code and Claude Code itself also write prompts,
	// which are not always marked as meta.
	if l.TurnOrigin == "host_synthetic" || origin.Kind == "auto-continuation" {
		b.notify(e, Notification{Kind: NotifyHostEvent, Text: blockText(blocks)})
		return
	}
	b.prompt(e, blocks, origin.Kind, l.IsMeta)
}

// annotate copies what the line's toolUseResult object adds onto its tool
// result. It is not always an object, and says nothing about which block it
// describes when there are several.
func annotate(blocks []Block, toolUseResult json.RawMessage) {
	if len(blocks) != 1 {
		return
	}
	var r struct {
		AgentID string `json:"agentId"`
		Stdout  string `json:"stdout"`
		Stderr  string `json:"stderr"`
	}
	if decode(toolUseResult, &r) != nil {
		return
	}
	blocks[0].AgentID, blocks[0].Stdout, blocks[0].Stderr = r.AgentID, r.Stdout, r.Stderr
}

// prompt classifies the content of a user-role line: most are what the user
// said, some are things Claude Code put there.
func (b *builder) prompt(e Entry, blocks []Block, origin string, meta bool) {
	text := strings.TrimSpace(blockText(blocks))
	note := func(kind, text string) { b.notify(e, Notification{Kind: kind, Text: text}) }
	switch {
	case origin == "task-notification" || strings.HasPrefix(text, "<task-notification>"):
		note(NotifyTaskNotification, text)
		return
	case meta:
		kind := NotifyMeta
		switch origin {
		case "peer":
			kind = NotifyPeer
		case "coordinator":
			kind = NotifyCoordinator
		}
		note(kind, text)
		return
	}
	blocks = withoutReminders(blocks)
	if len(blocks) == 0 {
		note(NotifySystemReminder, text)
		return
	}
	text = strings.TrimSpace(blockText(blocks))
	switch {
	case origin == "" && strings.HasPrefix(text, "[Request interrupted"):
		note(NotifyInterrupted, text)
		return
	case strings.HasPrefix(text, "<side-sessions-event"):
		note(NotifyHostEvent, text)
		return
	case hasAnyPrefix(text, "<local-command-stdout>", "<local-command-stderr>", "<bash-stdout>", "<bash-stderr>"):
		note(NotifyCommandOutput, text)
		return
	case hasAnyPrefix(text, "<command-name>", "<command-message>"):
		if name := tagContent(text, "command-name"); name != "" {
			command := strings.TrimSpace(name + " " + tagContent(text, "command-args"))
			blocks = []Block{{Type: BlockText, Text: command}}
		}
	case strings.HasPrefix(text, "<bash-input>"):
		blocks = []Block{{Type: BlockText, Text: "! " + tagContent(text, "bash-input")}}
	}
	b.message(e, RoleUser, blocks)
}

// withoutReminders removes the system reminders at the start of each text
// block, and the blocks that held nothing else.
func withoutReminders(blocks []Block) []Block {
	const open, end = "<system-reminder>", "</system-reminder>"
	var kept []Block
	for _, x := range blocks {
		if x.Type == BlockText {
			stripped := false
			for {
				rest, ok := strings.CutPrefix(strings.TrimSpace(x.Text), open)
				if !ok {
					break
				}
				_, after, ok := strings.Cut(rest, end)
				if !ok {
					break
				}
				x.Text, stripped = strings.TrimSpace(after), true
			}
			if stripped && x.Text == "" {
				continue
			}
		}
		kept = append(kept, x)
	}
	return kept
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	return slices.ContainsFunc(prefixes, func(p string) bool { return strings.HasPrefix(s, p) })
}

// tagContent returns what is between <tag> and </tag> in s, trimmed.
func tagContent(s, tag string) string {
	_, rest, ok := strings.Cut(s, "<"+tag+">")
	if !ok {
		return ""
	}
	inner, _, ok := strings.Cut(rest, "</"+tag+">")
	if !ok {
		return ""
	}
	return strings.TrimSpace(inner)
}

// contentBlocks reads a content field, which is a string or a list of blocks.
func contentBlocks(content json.RawMessage) []Block {
	if len(content) == 0 {
		return nil
	}
	if content[0] == '"' {
		var s string
		if decode(content, &s) != nil || s == "" {
			return nil
		}
		return []Block{{Type: BlockText, Text: s}}
	}
	var raw []rawBlock
	if decode(content, &raw) != nil {
		return nil
	}
	var blocks []Block
	for _, r := range raw {
		x := Block{Type: name(r.Type)}
		switch r.Type {
		case "":
			continue
		case BlockText:
			x.Text = r.Text
		case BlockThinking, "redacted_thinking":
			x.Type, x.Text = BlockThinking, r.Thinking
		case BlockImage:
			// The data is not kept: the app shows "[image]".
		case BlockToolUse:
			x.ToolUseID, x.Name, x.Input = boundID(r.ID), name(r.Name), r.Input
		case BlockToolResult:
			x.ToolUseID, x.IsError, x.Text = boundID(r.ToolUseID), r.IsError, resultText(r.Content)
		}
		blocks = append(blocks, x)
	}
	return blocks
}

// resultText flattens the content of a tool result; what is not text is named
// in brackets.
func resultText(content json.RawMessage) string {
	if len(content) == 0 {
		return ""
	}
	if content[0] == '"' {
		var s string
		decode(content, &s)
		return s
	}
	var raw []rawBlock
	decode(content, &raw)
	var parts []string
	for _, r := range raw {
		switch {
		case r.Type == BlockText:
			parts = append(parts, r.Text)
		case r.ToolName != "":
			parts = append(parts, "["+r.Type+" "+r.ToolName+"]")
		case r.Type != "":
			parts = append(parts, "["+r.Type+"]")
		}
	}
	return strings.Join(parts, "\n")
}

func blockText(blocks []Block) string {
	var parts []string
	for _, x := range blocks {
		if x.Type == BlockText {
			parts = append(parts, x.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func (b *builder) assistant(e Entry, l *rawLine) {
	var m rawMessage
	decode(l.Message, &m)
	m.Model = name(m.Model)
	blocks := contentBlocks(m.Content)
	at, known := b.messages[m.ID]
	if !known {
		if m.Model != "" && m.Model != syntheticModel {
			if b.model != "" && b.model != m.Model {
				b.add(Entry{Type: EntryModelChange, Time: e.Time, ModelChange: &ModelChange{From: b.model, To: m.Model}})
			}
			b.model = m.Model
		}
		at = len(b.t.Entries)
		b.message(e, RoleAssistant, nil)
		b.t.Entries[at].Message.APIID = m.ID
		if m.ID != "" {
			b.messages[m.ID] = at
		}
	}
	entry := &b.t.Entries[at]
	msg := entry.Message
	entry.EndTime = max(entry.EndTime, e.Time)
	msg.Blocks = append(msg.Blocks, blocks...)
	if m.Model != "" {
		msg.Model = m.Model
	}
	if m.StopReason != "" {
		msg.StopReason = name(m.StopReason)
	}
	if effort := cmp.Or(l.Effort, l.PerTurnEffort); effort != "" {
		msg.Effort = name(effort)
	}
	msg.APIError = msg.APIError || l.IsAPIErrorMessage
	// Every line of a message repeats its usage, which is counted once. Should
	// they differ, the one with the most output is the complete one.
	if m.Usage != nil {
		if u := m.Usage.usage(); msg.Usage == nil || u.Output >= msg.Usage.Output {
			msg.Usage = &u
		}
	}
}

func (b *builder) system(e Entry, l *rawLine) {
	if l.Subtype == "compact_boundary" {
		var meta struct {
			Trigger    string `json:"trigger"`
			PreTokens  int64  `json:"preTokens"`
			PostTokens int64  `json:"postTokens"`
		}
		decode(l.CompactMetadata, &meta)
		e.Type = EntryCompaction
		e.Compaction = &Compaction{Trigger: name(meta.Trigger), PreTokens: meta.PreTokens, PostTokens: meta.PostTokens}
		b.compaction = len(b.t.Entries)
		b.add(e)
		return
	}
	var content string
	decode(l.Content, &content)
	b.notify(e, Notification{
		Kind:       name(cmp.Or(l.Subtype, "system")),
		Level:      name(l.Level),
		Text:       content,
		DurationMs: l.DurationMs,
	})
}

// compactSummary attaches the summary to the boundary before it.
func (b *builder) compactSummary(e Entry, summary string) {
	if b.compaction >= 0 {
		b.t.Entries[b.compaction].Compaction.Summary = summary
		b.compaction = -1
		return
	}
	e.Type = EntryCompaction
	e.Compaction = &Compaction{Summary: summary}
	b.add(e)
}

func (b *builder) attachment(e Entry, l *rawLine) {
	var a rawAttachment
	decode(l.Attachment, &a)
	switch a.Type {
	case "queued_command":
		// A message that arrived while the assistant was working has no user
		// line of its own.
		blocks := contentBlocks(a.Prompt)
		if len(blocks) == 0 {
			return
		}
		origin := cmp.Or(a.Origin.Kind, a.CommandMode)
		// Only what a person typed is a user message.
		meta := a.IsMeta || origin != "human" && origin != "prompt"
		b.prompt(e, blocks, origin, meta)
	case "prompt_snapshot":
		// The system prompt is recorded again and again; keep each change.
		if len(a.SystemPrompt) == 0 || slices.Equal(a.SystemPrompt, b.systemPrompt) {
			return
		}
		b.systemPrompt = a.SystemPrompt
		blocks := make([]Block, len(a.SystemPrompt))
		for i, part := range a.SystemPrompt {
			blocks[i] = Block{Type: BlockText, Text: part}
		}
		b.message(e, RoleSystemPrompt, blocks)
	}
}

// finish does what needs the entries to be complete: it marks the inline ones,
// pairs tool calls with their results and prices the assistant messages, whose
// usage is final only now.
func (b *builder) finish() *Transcript {
	b.t.pair()
	for i := range b.t.Entries {
		b.t.Entries[i].Inline = b.t.Entries[i].inline()
		m := b.t.Entries[i].Message
		if m == nil || m.Usage == nil || m.Model == syntheticModel {
			continue
		}
		cost, known := Price(m.Model, *m.Usage)
		m.Cost = cost
		m.UnknownPrice = !known && !m.Usage.isZero()
	}
	return b.t
}
