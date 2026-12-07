package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"ccviewer/internal/transcript"
)

const (
	// PageSize is the most entries one call of Entries returns.
	PageSize = 200
	// maxResultRunes is where a tool result is cut; ToolResult has the rest.
	maxResultRunes = 20000
	// Lengths of the one-line previews of a message (spec 02b sections 9.6
	// and 10).
	listPreviewRunes     = 140
	neighborPreviewRunes = 160
)

// Detail is a session without its entries: its list row, which its overview
// repeats, and the figures of its own transcript.
type Detail struct {
	Row
	// StartCwd is the first working directory, Branch the last git branch.
	StartCwd string           `json:"startCwd"`
	Branch   string           `json:"branch"`
	Stats    transcript.Stats `json:"stats"`
	// EntryCount is the number of entries; the indexes of Turns refer to them.
	EntryCount   int               `json:"entryCount"`
	Turns        []transcript.Turn `json:"turns"`
	UserMessages []MessageRef      `json:"userMessages"`
	// Unlinked are the sub-agents no tool call is known to have run.
	Unlinked []SubagentInfo `json:"unlinked"`
	// BadLines and UnreadableSubagents count what could not be read.
	BadLines            int `json:"badLines"`
	UnreadableSubagents int `json:"unreadableSubagents"`
}

// Entry is one record of a transcript as a page shows it.
type Entry struct {
	// Index is the position among the entries of the transcript.
	Index int                  `json:"index"`
	Type  transcript.EntryType `json:"type"`
	// ID addresses a message; a model change has none.
	ID       string `json:"id"`
	ParentID string `json:"parentId"`
	// Time is in Unix milliseconds, 0 when unknown; EndTime is when an
	// assistant message was finished.
	Time    int64 `json:"time"`
	EndTime int64 `json:"endTime"`
	// Inline marks what the conversation shows by default.
	Inline bool `json:"inline"`

	Message      *Message                 `json:"message,omitempty"`
	ModelChange  *transcript.ModelChange  `json:"modelChange,omitempty"`
	Compaction   *transcript.Compaction   `json:"compaction,omitempty"`
	Notification *transcript.Notification `json:"notification,omitempty"`
}

// Message is a message entry. The fields after Blocks are those of an
// assistant message.
type Message struct {
	Role transcript.Role `json:"role"`
	// Blocks is empty for a tool result, whose content is shown with the call
	// it answers.
	Blocks       []Block           `json:"blocks"`
	Model        string            `json:"model"`
	Effort       string            `json:"effort"`
	StopReason   string            `json:"stopReason"`
	Usage        *transcript.Usage `json:"usage,omitempty"`
	Cost         float64           `json:"cost"`
	UnknownPrice bool              `json:"unknownPrice"`
	APIError     bool              `json:"apiError"`
}

// Block is one content block: text, thinking, an image or a tool call.
type Block struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	// The rest belongs to a tool call. Hint says in one line what it is about.
	ToolUseID string          `json:"toolUseId,omitempty"`
	Name      string          `json:"name,omitempty"`
	Hint      string          `json:"hint,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	// Result is absent when the call has none.
	Result   *ToolResult   `json:"result,omitempty"`
	Subagent *SubagentInfo `json:"subagent,omitempty"`
}

// ToolResult is what came back to a tool call. Stdout and Stderr are those of
// a shell command. Truncated reports that one of the three texts was cut.
type ToolResult struct {
	IsError   bool   `json:"isError"`
	Text      string `json:"text"`
	Stdout    string `json:"stdout"`
	Stderr    string `json:"stderr"`
	Truncated bool   `json:"truncated"`
}

// SubagentInfo names a sub-agent. Its cost includes that of the sub-agents it
// ran itself.
type SubagentInfo struct {
	AgentID string `json:"agentId"`
	// ToolUseID is the call that ran it, "" when unlinked.
	ToolUseID    string  `json:"toolUseId"`
	AgentType    string  `json:"agentType"`
	Description  string  `json:"description"`
	Cost         float64 `json:"cost"`
	UnknownPrice bool    `json:"unknownPrice"`
}

// EntriesResult is one page of the entries of a session.
type EntriesResult struct {
	From    int     `json:"from"`
	Total   int     `json:"total"`
	Entries []Entry `json:"entries"`
}

// SubagentResult is the conversation of a sub-agent. The indexes of Turns
// refer to Entries.
type SubagentResult struct {
	Subagent SubagentInfo      `json:"subagent"`
	Entries  []Entry           `json:"entries"`
	Turns    []transcript.Turn `json:"turns"`
}

// MessageRef points at a message.
type MessageRef struct {
	ID   string          `json:"id"`
	Role transcript.Role `json:"role"`
	Time int64           `json:"time"`
	// Preview is the start of its text, on one line. It is "" for a message of
	// tool calls only, and in the navigation list.
	Preview string `json:"preview"`
}

// MessagePage is one message of a session. Name and Title are the session's.
// When Found is false there is no Entry, Position or neighbor.
type MessagePage struct {
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Found     bool   `json:"found"`
	// Position counts from 1 among the Total messages of Nav.
	Position int         `json:"position"`
	Total    int         `json:"total"`
	Entry    *Entry      `json:"entry,omitempty"`
	Previous *MessageRef `json:"previous,omitempty"`
	Next     *MessageRef `json:"next,omitempty"`
	// Nav lists every message but the tool results, in order.
	Nav          []MessageRef `json:"nav"`
	UserMessages []MessageRef `json:"userMessages"`
}

// open returns the parsed session behind a file, from memory when its files
// have not changed.
func (s *Service) open(ctx context.Context, file string) (location, *transcript.Session, error) {
	if err := ctx.Err(); err != nil {
		return location{}, nil, err
	}
	at, err := s.resolve(file)
	if err != nil {
		return at, nil, err
	}
	session, err := s.loaded.get(at.path, keyOf(at.path, at.info), func() (*transcript.Session, error) {
		return transcript.Load(at.path)
	})
	if errors.Is(err, fs.ErrNotExist) {
		err = ErrNotFound
	}
	return at, session, err
}

// Open returns the parsed session behind a file. What it returns is shared and
// must not be changed.
func (s *Service) Open(ctx context.Context, file string) (*transcript.Session, error) {
	_, session, err := s.open(ctx, file)
	return session, err
}

// Detail returns a session without its entries.
func (s *Service) Detail(ctx context.Context, file string) (Detail, error) {
	at, session, err := s.open(ctx, file)
	if err != nil {
		return Detail{}, err
	}
	recorded, err := s.records(ctx, at.id)
	if err != nil {
		return Detail{}, err
	}
	main := session.Main
	d := Detail{
		Row:                 recorded.row(at.rel, session.Summary()),
		StartCwd:            main.StartCwd,
		Branch:              main.Branch,
		Stats:               main.Stats(),
		EntryCount:          len(main.Entries),
		Turns:               session.Turns(main),
		UserMessages:        userMessages(main),
		Unlinked:            []SubagentInfo{},
		BadLines:            main.BadLines,
		UnreadableSubagents: session.UnreadableSubagents,
	}
	for _, a := range session.Unlinked() {
		d.Unlinked = append(d.Unlinked, subagentInfo(a))
	}
	return d, nil
}

// Entries returns up to count entries of a session from the index from. A
// count that is not between 1 and PageSize means PageSize.
func (s *Service) Entries(ctx context.Context, file string, from, count int) (EntriesResult, error) {
	_, session, err := s.open(ctx, file)
	if err != nil {
		return EntriesResult{}, err
	}
	total := len(session.Main.Entries)
	if count <= 0 || count > PageSize {
		count = PageSize
	}
	from = min(max(from, 0), total)
	result := EntriesResult{From: from, Total: total, Entries: []Entry{}}
	for i := from; i < min(from+count, total); i++ {
		result.Entries = append(result.Entries, entryView(session, session.Main, i))
	}
	return result, nil
}

// Subagent returns the conversation of a sub-agent of the session. id is the
// tool use id of the call that ran it, or the agent id of an unlinked one.
func (s *Service) Subagent(ctx context.Context, file, id string) (SubagentResult, error) {
	_, session, err := s.open(ctx, file)
	if err != nil {
		return SubagentResult{}, err
	}
	agent := session.Subagent(id)
	if agent == nil {
		unlinked := session.Unlinked()
		if i := slices.IndexFunc(unlinked, func(a *transcript.Subagent) bool { return a.AgentID == id }); i >= 0 {
			agent = unlinked[i]
		}
	}
	if agent == nil {
		return SubagentResult{}, ErrNotFound
	}
	result := SubagentResult{
		Subagent: subagentInfo(agent),
		Entries:  []Entry{},
		Turns:    session.Turns(agent.Transcript),
	}
	for i := range agent.Transcript.Entries {
		result.Entries = append(result.Entries, entryView(session, agent.Transcript, i))
	}
	return result, nil
}

// ToolResult returns the whole result of a tool call of the session or of one
// of its sub-agents.
func (s *Service) ToolResult(ctx context.Context, file, toolUseID string) (ToolResult, error) {
	_, session, err := s.open(ctx, file)
	if err != nil {
		return ToolResult{}, err
	}
	transcripts := []*transcript.Transcript{session.Main}
	for _, a := range session.Subagents {
		transcripts = append(transcripts, a.Transcript)
	}
	for _, t := range transcripts {
		if x := t.Result(toolUseID); x != nil && t.Call(toolUseID) != nil {
			return ToolResult{IsError: x.IsError, Text: x.Text, Stdout: x.Stdout, Stderr: x.Stderr}, nil
		}
	}
	return ToolResult{}, ErrNotFound
}

// Message returns one message of a session with its place among the others. An
// id the session does not have is not an error: Found is false (spec 02b
// section 10).
func (s *Service) Message(ctx context.Context, file, messageID string) (MessagePage, error) {
	at, session, err := s.open(ctx, file)
	if err != nil {
		return MessagePage{}, err
	}
	recorded, err := s.records(ctx, at.id)
	if err != nil {
		return MessagePage{}, err
	}
	main := session.Main
	page := MessagePage{
		SessionID:    at.id,
		Name:         recorded.names[at.id],
		Title:        session.Summary().Title,
		Nav:          []MessageRef{},
		UserMessages: userMessages(main),
	}
	var indexes []int // of the entries listed in Nav
	for i := range main.Entries {
		e := &main.Entries[i]
		if e.Message == nil || e.Message.Role == transcript.RoleToolResult || e.ID == "" {
			continue
		}
		indexes = append(indexes, i)
		page.Nav = append(page.Nav, MessageRef{ID: e.ID, Role: e.Message.Role, Time: e.Time})
	}
	page.Total = len(page.Nav)
	current := slices.IndexFunc(page.Nav, func(r MessageRef) bool { return r.ID == messageID })
	if current < 0 {
		return page, nil
	}
	neighbor := func(i int) *MessageRef {
		if i < 0 || i >= len(indexes) {
			return nil
		}
		ref := messageRef(&main.Entries[indexes[i]], neighborPreviewRunes)
		return &ref
	}
	entry := entryView(session, main, indexes[current])
	page.Found, page.Position, page.Entry = true, current+1, &entry
	page.Previous, page.Next = neighbor(current-1), neighbor(current+1)
	return page, nil
}

func userMessages(t *transcript.Transcript) []MessageRef {
	refs := []MessageRef{}
	for i := range t.Entries {
		if e := &t.Entries[i]; e.Message != nil && e.Message.Role == transcript.RoleUser {
			refs = append(refs, messageRef(e, listPreviewRunes))
		}
	}
	return refs
}

// messageRef points at a message entry, with a preview of at most max
// characters.
func messageRef(e *transcript.Entry, max int) MessageRef {
	text := strings.Join(strings.Fields(e.Message.Text()), " ")
	isImage := func(x transcript.Block) bool { return x.Type == transcript.BlockImage }
	if text == "" && slices.ContainsFunc(e.Message.Blocks, isImage) {
		text = "[image]"
	}
	preview, _ := clip(text, max)
	return MessageRef{ID: e.ID, Role: e.Message.Role, Time: e.Time, Preview: preview}
}

func subagentInfo(a *transcript.Subagent) SubagentInfo {
	return SubagentInfo{
		AgentID:      a.AgentID,
		ToolUseID:    a.ToolUseID,
		AgentType:    a.AgentType,
		Description:  a.Description,
		Cost:         a.TotalCost,
		UnknownPrice: a.UnknownPrice,
	}
}

// entryView copies entry i of t, a transcript of the session, which stays as it
// is: it is shared between calls.
func entryView(session *transcript.Session, t *transcript.Transcript, i int) Entry {
	e := &t.Entries[i]
	view := Entry{
		Index:        i,
		Type:         e.Type,
		ID:           e.ID,
		ParentID:     e.ParentID,
		Time:         e.Time,
		EndTime:      e.EndTime,
		Inline:       e.Inline,
		ModelChange:  e.ModelChange,
		Compaction:   e.Compaction,
		Notification: e.Notification,
	}
	m := e.Message
	if m == nil {
		return view
	}
	view.Message = &Message{
		Role:         m.Role,
		Blocks:       []Block{},
		Model:        m.Model,
		Effort:       m.Effort,
		StopReason:   m.StopReason,
		Usage:        m.Usage,
		Cost:         m.Cost,
		UnknownPrice: m.UnknownPrice,
		APIError:     m.APIError,
	}
	for _, x := range m.Blocks {
		// A result is shown with the call it answers, never on its own.
		if x.Type == transcript.BlockToolResult {
			continue
		}
		block := Block{Type: x.Type, Text: x.Text}
		if x.Type == transcript.BlockToolUse {
			block.ToolUseID, block.Name = x.ToolUseID, x.Name
			block.Hint = transcript.Hint(x.Input)
			block.Input = encodable(x.Input)
			if r := t.Result(x.ToolUseID); r != nil {
				block.Result = clippedResult(r)
			}
			if a := session.Subagent(x.ToolUseID); a != nil {
				info := subagentInfo(a)
				block.Subagent = &info
			}
		}
		view.Message.Blocks = append(view.Message.Blocks, block)
	}
	return view
}

func clippedResult(x *transcript.Block) *ToolResult {
	text, cutText := clip(x.Text, maxResultRunes)
	stdout, cutOut := clip(x.Stdout, maxResultRunes)
	stderr, cutErr := clip(x.Stderr, maxResultRunes)
	return &ToolResult{
		IsError:   x.IsError,
		Text:      text,
		Stdout:    stdout,
		Stderr:    stderr,
		Truncated: cutText || cutOut || cutErr,
	}
}

// clip cuts s after max characters and reports whether it did.
func clip(s string, max int) (string, bool) {
	n := 0
	for i := range s {
		if n == max {
			return s[:i], true
		}
		n++
	}
	return s, false
}

// encodable returns the arguments of a call in a form that can be sent to a
// page. They are passed on as written, but the encoder of the bindings refuses
// what a transcript may hold: a repeated key, or half of a surrogate pair left
// by text cut in the middle of a character. One such call would fail the whole
// reply, so its arguments are rewritten.
func encodable(input json.RawMessage) json.RawMessage {
	if len(input) == 0 || jsontext.Value(input).IsValid() {
		return input
	}
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.UseNumber()
	var value any
	if decoder.Decode(&value) != nil {
		return nil
	}
	rewritten, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return rewritten
}
