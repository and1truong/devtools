package appcore

import (
	"context"
	"encoding/json"

	"devtools/core/sessions"
)

// Sessions gives the pages the session list and the sessions in it. A file is
// the path of a Claude Code transcript relative to its sessions root, or the
// id of a Devin session; source names which.
type Sessions struct {
	deps *Holder
}

// NewSessions returns the service.
func NewSessions(deps *Holder) *Sessions { return &Sessions{deps: deps} }

// with runs call on the sessions of the source.
func with[T any](s *Sessions, source string, call func(*sessions.Service) (T, error)) (T, error) {
	src, err := s.deps.source(source)
	if err != nil {
		var none T
		return none, err
	}
	return call(src.Sessions)
}

// List scans the sessions of the source and returns them, the last active
// first.
func (s *Sessions) List(ctx context.Context, source string) (sessions.ListResult, error) {
	return with(s, source, func(v *sessions.Service) (sessions.ListResult, error) { return v.List(ctx) })
}

// Detail returns a session without its entries.
func (s *Sessions) Detail(ctx context.Context, source, file string) (sessions.Detail, error) {
	return with(s, source, func(v *sessions.Service) (sessions.Detail, error) { return v.Detail(ctx, file) })
}

// Entries returns a page of up to count entries, 200 at most, from the index
// from, with long content cut. A large page ends early: the next one starts at
// from plus the number of entries.
func (s *Sessions) Entries(ctx context.Context, source, file string, from, count int) (sessions.EntriesResult, error) {
	return with(s, source, func(v *sessions.Service) (sessions.EntriesResult, error) {
		return v.Entries(ctx, file, from, count)
	})
}

// Subagent returns a page, as Entries does, of the conversation of the
// sub-agent a tool call ran. For an unlinked sub-agent the id is its agent id.
func (s *Sessions) Subagent(ctx context.Context, source, file, toolUseID string, from, count int) (sessions.SubagentResult, error) {
	return with(s, source, func(v *sessions.Service) (sessions.SubagentResult, error) {
		return v.Subagent(ctx, file, toolUseID, from, count)
	})
}

// ToolCall returns a tool call with its whole arguments and result.
func (s *Sessions) ToolCall(ctx context.Context, source, file, toolUseID string) (sessions.Block, error) {
	return with(s, source, func(v *sessions.Service) (sessions.Block, error) {
		return v.ToolCall(ctx, file, toolUseID)
	})
}

// Block returns one block of an entry with nothing cut; agentID is "" outside
// sub-agents.
func (s *Sessions) Block(ctx context.Context, source, file, agentID string, entryIndex, blockIndex int) (sessions.Block, error) {
	return with(s, source, func(v *sessions.Service) (sessions.Block, error) {
		return v.Block(ctx, file, agentID, entryIndex, blockIndex)
	})
}

// ToolInput returns the whole arguments of a tool call.
func (s *Sessions) ToolInput(ctx context.Context, source, file, toolUseID string) (json.RawMessage, error) {
	return with(s, source, func(v *sessions.Service) (json.RawMessage, error) {
		return v.ToolInput(ctx, file, toolUseID)
	})
}

// MessageText returns one text or thinking block of a message, whole.
func (s *Sessions) MessageText(ctx context.Context, source, file, messageID string, blockIndex int) (sessions.Block, error) {
	return with(s, source, func(v *sessions.Service) (sessions.Block, error) {
		return v.MessageText(ctx, file, messageID, blockIndex)
	})
}

// Message returns one message with its place in the session, long content cut.
func (s *Sessions) Message(ctx context.Context, source, file, messageID string) (sessions.MessagePage, error) {
	return with(s, source, func(v *sessions.Service) (sessions.MessagePage, error) {
		return v.Message(ctx, file, messageID)
	})
}

// Rename sets the name of the session with the id; "" clears it.
func (s *Sessions) Rename(ctx context.Context, source, id, name string) error {
	src, err := s.deps.source(source)
	if err != nil {
		return err
	}
	return src.Sessions.Rename(ctx, id, name)
}

// Trash moves the session file to the Trash, or hides the Devin session.
func (s *Sessions) Trash(ctx context.Context, source, file string) error {
	src, err := s.deps.source(source)
	if err != nil {
		return err
	}
	return src.Sessions.Trash(ctx, file)
}
