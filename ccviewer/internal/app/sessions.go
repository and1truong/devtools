package app

import (
	"context"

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

// Entries returns up to count entries, 200 at most, from the index from.
func (s *Sessions) Entries(ctx context.Context, file string, from, count int) (sessions.EntriesResult, error) {
	return with(s, func(v *sessions.Service) (sessions.EntriesResult, error) {
		return v.Entries(ctx, file, from, count)
	})
}

// Subagent returns the conversation of the sub-agent a tool call ran. For an
// unlinked sub-agent the id is its agent id.
func (s *Sessions) Subagent(ctx context.Context, file, toolUseID string) (sessions.SubagentResult, error) {
	return with(s, func(v *sessions.Service) (sessions.SubagentResult, error) {
		return v.Subagent(ctx, file, toolUseID)
	})
}

// ToolResult returns the whole result of a tool call.
func (s *Sessions) ToolResult(ctx context.Context, file, toolUseID string) (sessions.ToolResult, error) {
	return with(s, func(v *sessions.Service) (sessions.ToolResult, error) {
		return v.ToolResult(ctx, file, toolUseID)
	})
}

// Message returns one message with its place in the session.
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
