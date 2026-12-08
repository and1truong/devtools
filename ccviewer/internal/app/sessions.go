package app

import (
	"context"
	"encoding/json"

	"github.com/egoist/mygo"

	"ccviewer/internal/sessions"
)

// SessionTrash is where trashed sessions go: into dir when one is configured,
// else to the system's trash.
func SessionTrash(dir string) sessions.Mover {
	if dir != "" {
		return sessions.NewDirMover(dir)
	}
	return sessions.MoverFunc(mygo.Shell.TrashItem)
}

// Sessions gives the pages the session list and the sessions in it. A file is
// the path of a transcript relative to the sessions root.
type Sessions struct {
	deps *Holder
}

// NewSessions returns the service.
func NewSessions(deps *Holder) *Sessions { return &Sessions{deps: deps} }

// with runs call on the sessions of the published Deps.
func with[T any](s *Sessions, call func(*sessions.Service) (T, error)) (T, error) {
	d, err := s.deps.Get()
	if err != nil {
		var none T
		return none, err
	}
	return call(d.Sessions)
}

// List scans the sessions and returns them, the last active first.
func (s *Sessions) List(ctx context.Context) (sessions.ListResult, error) {
	return with(s, func(v *sessions.Service) (sessions.ListResult, error) { return v.List(ctx) })
}

// Detail returns a session without its entries.
func (s *Sessions) Detail(ctx context.Context, file string) (sessions.Detail, error) {
	return with(s, func(v *sessions.Service) (sessions.Detail, error) { return v.Detail(ctx, file) })
}

// Entries returns a page of up to count entries, 200 at most, from the index
// from, with long content cut. A large page ends early: the next one starts at
// from plus the number of entries.
func (s *Sessions) Entries(ctx context.Context, file string, from, count int) (sessions.EntriesResult, error) {
	return with(s, func(v *sessions.Service) (sessions.EntriesResult, error) {
		return v.Entries(ctx, file, from, count)
	})
}

// Subagent returns a page, as Entries does, of the conversation of the
// sub-agent a tool call ran. For an unlinked sub-agent the id is its agent id.
func (s *Sessions) Subagent(ctx context.Context, file, toolUseID string, from, count int) (sessions.SubagentResult, error) {
	return with(s, func(v *sessions.Service) (sessions.SubagentResult, error) {
		return v.Subagent(ctx, file, toolUseID, from, count)
	})
}

// ToolCall returns a tool call with its whole arguments and result.
func (s *Sessions) ToolCall(ctx context.Context, file, toolUseID string) (sessions.Block, error) {
	return with(s, func(v *sessions.Service) (sessions.Block, error) {
		return v.ToolCall(ctx, file, toolUseID)
	})
}

// Block returns one block of an entry with nothing cut; agentID is "" outside
// sub-agents.
func (s *Sessions) Block(ctx context.Context, file, agentID string, entryIndex, blockIndex int) (sessions.Block, error) {
	return with(s, func(v *sessions.Service) (sessions.Block, error) {
		return v.Block(ctx, file, agentID, entryIndex, blockIndex)
	})
}

// ToolInput returns the whole arguments of a tool call.
func (s *Sessions) ToolInput(ctx context.Context, file, toolUseID string) (json.RawMessage, error) {
	return with(s, func(v *sessions.Service) (json.RawMessage, error) {
		return v.ToolInput(ctx, file, toolUseID)
	})
}

// MessageText returns one text or thinking block of a message, whole.
func (s *Sessions) MessageText(ctx context.Context, file, messageID string, blockIndex int) (sessions.Block, error) {
	return with(s, func(v *sessions.Service) (sessions.Block, error) {
		return v.MessageText(ctx, file, messageID, blockIndex)
	})
}

// Message returns one message with its place in the session, long content cut.
func (s *Sessions) Message(ctx context.Context, file, messageID string) (sessions.MessagePage, error) {
	return with(s, func(v *sessions.Service) (sessions.MessagePage, error) {
		return v.Message(ctx, file, messageID)
	})
}

// Rename sets the name of the session with the id; "" clears it.
func (s *Sessions) Rename(ctx context.Context, id, name string) error {
	d, err := s.deps.Get()
	if err != nil {
		return err
	}
	return d.Sessions.Rename(ctx, id, name)
}

// Trash moves the session file to the Trash.
func (s *Sessions) Trash(ctx context.Context, file string) error {
	d, err := s.deps.Get()
	if err != nil {
		return err
	}
	return d.Sessions.Trash(ctx, file)
}
