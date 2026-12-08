package sessions

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"errors"
	"io/fs"
	"slices"
	"strings"

	"ccviewer/internal/projects"
	"ccviewer/internal/transcript"
)

// A page of entries is bounded in bytes as well as in entries: a transcript
// holds file bodies, pasted logs and repeated system prompts, and a reply of
// tens of megabytes stalls the screen. What a page leaves out is there for the
// asking, one block or call at a time: Block and ToolCall. The page of one
// message is bounded too, with more room, and has MessageText, ToolInput,
// ToolCall and Block for the rest. These limits are for content: the ids and
// names a reply holds are bounded where package transcript reads them.
const (
	// PageSize is the most entries one page holds.
	PageSize = 200
	// maxTextRunes is where a page cuts a string: the text of a block, of a
	// compaction or of a notification, each string in the arguments of a tool
	// call, and each of the three texts of its result.
	maxTextRunes = 20000
	// maxMessageTextRunes is where the page of one message, which is there to
	// be read, cuts the text of a block. Arguments and results are cut as on a
	// page of entries.
	maxMessageTextRunes = 200000
	// maxInputBytes is the longest the arguments of a call can be after their
	// strings are cut; longer ones, of very many values, are left out whole.
	maxInputBytes = 256 << 10
	// maxEntryBytes bounds the strings of the blocks of one entry of a page,
	// maxMessageBytes those of the page of one message, and maxEntryBlocks the
	// number of blocks of either. A block of its own always fits.
	maxEntryBytes   = 1 << 20
	maxMessageBytes = 4 << 20
	maxEntryBlocks  = 500
	// maxPageBytes bounds the encoded entries of a page, which ends early
	// rather than pass it. It holds one entry at least.
	maxPageBytes = 4 << 20
	// maxLabelRunes is where the type and description of a sub-agent are cut.
	maxLabelRunes = 500
	// Lengths of the one-line previews of a message (spec 02b sections 9.6
	// and 10).
	listPreviewRunes     = 140
	neighborPreviewRunes = 160
)

// Detail is a session without its entries: its list row, which its overview
// repeats, and the figures of its own transcript.
type Detail struct {
	Row
	// ProjectManual marks a project the user assigned. DerivedProject is the
	// name the working directory points at, "" for none: what an automatic
	// project comes from.
	ProjectManual  bool   `json:"projectManual"`
	DerivedProject string `json:"derivedProject"`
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
	// Truncated reports that the summary of the compaction or the text of the
	// notification was cut; Block 0 of the entry has all of it.
	Truncated bool `json:"truncated,omitempty"`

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
	Blocks []Block `json:"blocks"`
	// OmittedBlocks counts the blocks after the last of Blocks that a page left
	// out.
	OmittedBlocks int               `json:"omittedBlocks,omitempty"`
	Model         string            `json:"model"`
	Effort        string            `json:"effort"`
	StopReason    string            `json:"stopReason"`
	Usage         *transcript.Usage `json:"usage,omitempty"`
	Cost          float64           `json:"cost"`
	UnknownPrice  bool              `json:"unknownPrice"`
	APIError      bool              `json:"apiError"`
}

// Block is one content block: text, thinking, an image or a tool call.
type Block struct {
	// Index is the position among the blocks of the message in the transcript.
	Index int    `json:"index"`
	Type  string `json:"type"`
	Text  string `json:"text,omitempty"`
	// Truncated reports that Text was cut.
	Truncated bool `json:"truncated,omitempty"`
	// The rest belongs to a tool call. Hint says in one line what it is about.
	ToolUseID string          `json:"toolUseId,omitempty"`
	Name      string          `json:"name,omitempty"`
	Hint      string          `json:"hint,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	// InputTruncated reports that strings of Input were cut, or that Input was
	// left out.
	InputTruncated bool `json:"inputTruncated,omitempty"`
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

// EntriesResult is one page of the entries of a session. It can hold fewer
// entries than asked for before the end is reached: the next page starts at
// From plus the number of Entries.
type EntriesResult struct {
	From    int     `json:"from"`
	Total   int     `json:"total"`
	Entries []Entry `json:"entries"`
}

// SubagentResult is one page of the conversation of a sub-agent, paged as
// EntriesResult is. Turns are those of the whole conversation; their indexes
// are the Index of its entries.
type SubagentResult struct {
	Subagent SubagentInfo      `json:"subagent"`
	From     int               `json:"from"`
	Total    int               `json:"total"`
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
	d.ProjectManual = recorded.projects.Assigned(d.ID)
	d.DerivedProject = projects.Derive(d.Cwd)
	for _, a := range session.Unlinked() {
		d.Unlinked = append(d.Unlinked, subagentInfo(a))
	}
	return d, nil
}

// Entries returns up to count entries of a session from the index from. A
// count that is not between 1 and PageSize means PageSize. Long content is cut
// and the page ends early when it grows too large (see the limits above).
func (s *Service) Entries(ctx context.Context, file string, from, count int) (EntriesResult, error) {
	_, session, err := s.open(ctx, file)
	if err != nil {
		return EntriesResult{}, err
	}
	result := EntriesResult{Total: len(session.Main.Entries)}
	result.From, result.Entries, err = page(session, session.Main, from, count)
	if err != nil {
		return EntriesResult{}, err
	}
	return result, nil
}

// Subagent returns a page of the conversation of a sub-agent of the session,
// from and count as for Entries. id is the tool use id of the call that ran it,
// or the agent id of an unlinked one.
func (s *Service) Subagent(ctx context.Context, file, id string, from, count int) (SubagentResult, error) {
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
		Total:    len(agent.Transcript.Entries),
		Turns:    session.Turns(agent.Transcript),
	}
	result.From, result.Entries, err = page(session, agent.Transcript, from, count)
	if err != nil {
		return SubagentResult{}, err
	}
	return result, nil
}

// ToolCall returns a tool call of the session or of one of its sub-agents with
// its whole arguments and result.
func (s *Service) ToolCall(ctx context.Context, file, toolUseID string) (Block, error) {
	_, session, err := s.open(ctx, file)
	if err != nil {
		return Block{}, err
	}
	transcripts := []*transcript.Transcript{session.Main}
	for _, a := range session.Subagents {
		transcripts = append(transcripts, a.Transcript)
	}
	for _, t := range transcripts {
		call := t.Call(toolUseID)
		if call == nil {
			continue
		}
		for i := range t.Entries {
			if m := t.Entries[i].Message; m != nil {
				for j := range m.Blocks {
					if &m.Blocks[j] == call {
						return blockView(session, t, m, j), nil
					}
				}
			}
		}
	}
	return Block{}, ErrNotFound
}

// Block returns one block of an entry with nothing cut. agentID is "" for the
// session's own transcript and the agent id of a sub-agent for one of its
// entries. blockIndex is the Index of the block; 0 of a compaction or of a
// notification is its text.
func (s *Service) Block(ctx context.Context, file, agentID string, entryIndex, blockIndex int) (Block, error) {
	_, session, err := s.open(ctx, file)
	if err != nil {
		return Block{}, err
	}
	t := session.Main
	if agentID != "" {
		i := slices.IndexFunc(session.Subagents, func(a *transcript.Subagent) bool { return a.AgentID == agentID })
		if i < 0 {
			return Block{}, ErrNotFound
		}
		t = session.Subagents[i].Transcript
	}
	if entryIndex < 0 || entryIndex >= len(t.Entries) || blockIndex < 0 {
		return Block{}, ErrNotFound
	}
	switch e := &t.Entries[entryIndex]; {
	case e.Compaction != nil && blockIndex == 0:
		return Block{Type: transcript.BlockText, Text: e.Compaction.Summary}, nil
	case e.Notification != nil && blockIndex == 0:
		return Block{Type: transcript.BlockText, Text: e.Notification.Text}, nil
	case e.Message != nil && blockIndex < len(e.Message.Blocks) && e.Message.Blocks[blockIndex].Type != transcript.BlockToolResult:
		return blockView(session, t, e.Message, blockIndex), nil
	}
	return Block{}, ErrNotFound
}

// ToolInput returns the whole arguments of a tool call of the session or of one
// of its sub-agents, nil when it has none.
func (s *Service) ToolInput(ctx context.Context, file, toolUseID string) (json.RawMessage, error) {
	call, err := s.ToolCall(ctx, file, toolUseID)
	return call.Input, err
}

// MessageText returns one text or thinking block of a message, as Message names
// it, with nothing cut. blockIndex is the Index of the block. It answers for one
// block only: all the text of a message can be tens of megabytes.
func (s *Service) MessageText(ctx context.Context, file, messageID string, blockIndex int) (Block, error) {
	_, session, err := s.open(ctx, file)
	if err != nil {
		return Block{}, err
	}
	entries := session.Main.Entries
	i := slices.IndexFunc(entries, func(e transcript.Entry) bool { return hasPage(&e) && e.ID == messageID })
	if i < 0 || blockIndex < 0 || blockIndex >= len(entries[i].Message.Blocks) {
		return Block{}, ErrNotFound
	}
	x := &entries[i].Message.Blocks[blockIndex]
	if x.Type != transcript.BlockText && x.Type != transcript.BlockThinking {
		return Block{}, ErrNotFound
	}
	return Block{Index: blockIndex, Type: x.Type, Text: x.Text}, nil
}

// hasPage reports whether an entry is a message with a page of its own: any but
// a tool result.
func hasPage(e *transcript.Entry) bool {
	return e.Message != nil && e.Message.Role != transcript.RoleToolResult && e.ID != ""
}

// Message returns one message of a session with its place among the others. Its
// blocks are cut as those of a page of entries are, with more room for text and
// for the whole (see the limits above). An id the session does not have is not
// an error: Found is false (spec 02b section 10).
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
		if !hasPage(e) {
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
	bound(entry.Message, maxMessageTextRunes, maxMessageBytes)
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
		AgentType:    label(a.AgentType),
		Description:  label(a.Description),
		Cost:         a.TotalCost,
		UnknownPrice: a.UnknownPrice,
	}
}

func label(s string) string {
	s, _ = clip(s, maxLabelRunes)
	return s
}

// page returns the entries of t, a transcript of the session, that a page from
// the index from holds, and where it starts.
func page(session *transcript.Session, t *transcript.Transcript, from, count int) (int, []Entry, error) {
	total := len(t.Entries)
	if count <= 0 || count > PageSize {
		count = PageSize
	}
	from = min(max(from, 0), total)
	entries, size := []Entry{}, 0
	for i := from; i < min(from+count, total); i++ {
		view := pageEntry(session, t, i)
		encoded, err := jsonv2.Marshal(view)
		if err != nil {
			return 0, nil, err
		}
		if size += len(encoded); size > maxPageBytes && len(entries) > 0 {
			break
		}
		entries = append(entries, view)
	}
	return from, entries, nil
}

// pageEntry is entry i of t as a page shows it: with long content cut.
func pageEntry(session *transcript.Session, t *transcript.Transcript, i int) Entry {
	view := entryView(session, t, i)
	if view.Compaction != nil {
		c := *view.Compaction
		c.Summary, view.Truncated = clip(c.Summary, maxTextRunes)
		view.Compaction = &c
	}
	if view.Notification != nil {
		n := *view.Notification
		n.Text, view.Truncated = clip(n.Text, maxTextRunes)
		view.Notification = &n
	}
	if view.Message != nil {
		bound(view.Message, maxTextRunes, maxEntryBytes)
	}
	return view
}

// bound cuts a message copied from a transcript to what one reply holds: at most
// maxEntryBlocks blocks, each cut by clipBlock, and maxBytes of their strings.
// The names of a block count first, as a listed block always shows them: a
// block whose names have no room is left out with those after it. One there is
// no room for the content of is listed empty.
func bound(m *Message, maxText, maxBytes int) {
	listed, left := 0, maxBytes
	for ; listed < min(len(m.Blocks), maxEntryBlocks); listed++ {
		size := nameBytes(&m.Blocks[listed])
		if size > left {
			break
		}
		left -= size
	}
	m.Blocks, m.OmittedBlocks = m.Blocks[:listed], len(m.Blocks)-listed
	for i := range m.Blocks {
		x := &m.Blocks[i]
		clipBlock(x, maxText)
		if size := contentBytes(x); size <= left {
			left -= size
		} else {
			empty(x)
		}
	}
}

// nameBytes is the size of what names a block and what it ran. Each of these
// strings is short, but the blocks can be many.
func nameBytes(x *Block) int {
	n := len(x.Type) + len(x.ToolUseID) + len(x.Name) + len(x.Hint)
	if a := x.Subagent; a != nil {
		n += len(a.AgentID) + len(a.ToolUseID) + len(a.AgentType) + len(a.Description)
	}
	return n
}

// clipBlock cuts what is long in a block copied from a transcript: its text
// after maxText characters, its arguments and result as on any page.
func clipBlock(x *Block, maxText int) {
	x.Text, x.Truncated = clip(x.Text, maxText)
	x.Input, x.InputTruncated = clippedInput(x.Input)
	if x.Result != nil {
		x.Result = clippedResult(*x.Result)
	}
}

// contentBytes is the size of what a block holds that can be long. The keys of
// the arguments are in len(x.Input) with their values.
func contentBytes(x *Block) int {
	n := len(x.Text) + len(x.Input)
	if r := x.Result; r != nil {
		n += len(r.Text) + len(r.Stdout) + len(r.Stderr)
	}
	return n
}

// empty takes the content out of a block of a page that has no room for it.
func empty(x *Block) {
	x.Truncated = x.Truncated || x.Text != ""
	x.InputTruncated = x.InputTruncated || len(x.Input) > 0
	x.Text, x.Input = "", nil
	if r := x.Result; r != nil {
		r.Truncated = r.Truncated || r.Text != "" || r.Stdout != "" || r.Stderr != ""
		r.Text, r.Stdout, r.Stderr = "", "", ""
	}
}

// entryView copies entry i of t, a transcript of the session, with nothing cut.
// The transcript stays as it is: it is shared between calls.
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
	for j := range m.Blocks {
		// A result is shown with the call it answers, never on its own.
		if m.Blocks[j].Type != transcript.BlockToolResult {
			view.Message.Blocks = append(view.Message.Blocks, blockView(session, t, m, j))
		}
	}
	return view
}

// blockView copies block j of a message of t, with nothing cut.
func blockView(session *transcript.Session, t *transcript.Transcript, m *transcript.Message, j int) Block {
	x := &m.Blocks[j]
	block := Block{Index: j, Type: x.Type, Text: x.Text}
	if x.Type != transcript.BlockToolUse {
		return block
	}
	block.ToolUseID, block.Name = x.ToolUseID, x.Name
	block.Hint = transcript.Hint(x.Input)
	block.Input = encodable(x.Input)
	if r := t.Result(x.ToolUseID); r != nil {
		block.Result = &ToolResult{IsError: r.IsError, Text: r.Text, Stdout: r.Stdout, Stderr: r.Stderr}
	}
	if a := session.Subagent(x.ToolUseID); a != nil {
		info := subagentInfo(a)
		block.Subagent = &info
	}
	return block
}

func clippedResult(r ToolResult) *ToolResult {
	var cutText, cutOut, cutErr bool
	r.Text, cutText = clip(r.Text, maxTextRunes)
	r.Stdout, cutOut = clip(r.Stdout, maxTextRunes)
	r.Stderr, cutErr = clip(r.Stderr, maxTextRunes)
	r.Truncated = cutText || cutOut || cutErr
	return &r
}

// clippedInput returns the arguments of a call, in the form encodable gave
// them, as a page shows them: with every long string value cut, and left out
// when that is not enough. It reports whether anything is missing.
func clippedInput(input json.RawMessage) (json.RawMessage, bool) {
	// Arguments this short hold no string that is too long.
	if len(input) <= maxTextRunes {
		return input, false
	}
	value, err := decodeValue(input)
	if err != nil {
		return nil, true
	}
	value, cut := clipStrings(value)
	if cut {
		if input, err = json.Marshal(value); err != nil {
			return nil, true
		}
	}
	if len(input) > maxInputBytes {
		return nil, true
	}
	return input, cut
}

// clipStrings cuts the strings of a decoded JSON value, in place where it can,
// and reports whether it cut any.
func clipStrings(value any) (any, bool) {
	cut := false
	switch v := value.(type) {
	case string:
		return clip(v, maxTextRunes)
	case []any:
		for i := range v {
			var c bool
			v[i], c = clipStrings(v[i])
			cut = cut || c
		}
	case map[string]any:
		for key := range v {
			var c bool
			v[key], c = clipStrings(v[key])
			cut = cut || c
		}
	}
	return value, cut
}

// decodeValue decodes JSON keeping numbers as written.
func decodeValue(data []byte) (value any, err error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	err = decoder.Decode(&value)
	return value, err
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
	value, err := decodeValue(input)
	if err != nil {
		return nil
	}
	rewritten, err := json.Marshal(value)
	if err != nil {
		return nil
	}
	return rewritten
}
