package appcore

import (
	"context"

	"devtools/core/insights"
)

// Insights gives the pages the summaries and learnings of sessions, made with
// the Claude Code CLI. A file is the path of a Claude Code transcript relative
// to its sessions root, or the id of a Devin session; source names which.
type Insights struct {
	deps *Holder
}

// NewInsights returns the service.
func NewInsights(deps *Holder) *Insights { return &Insights{deps: deps} }

// Get returns the insights of a session and the kinds there are.
func (i *Insights) Get(ctx context.Context, source, file string) (insights.InsightList, error) {
	src, err := i.deps.source(source)
	if err != nil {
		return insights.InsightList{}, err
	}
	return src.Insights.Get(ctx, file)
}

// Create generates the insight of the kind, which takes up to 5 minutes, and
// returns it. Giving the call up stops it and stores nothing.
func (i *Insights) Create(ctx context.Context, source, file, kind string) (insights.Insight, error) {
	src, err := i.deps.source(source)
	if err != nil {
		return insights.Insight{}, err
	}
	return src.Insights.Create(ctx, file, kind)
}

// Running returns the kinds being generated for the session with the id.
func (i *Insights) Running(ctx context.Context, source, id string) ([]string, error) {
	src, err := i.deps.source(source)
	if err != nil {
		return nil, err
	}
	return src.Insights.Running(id)
}

// RunningAll returns the kinds being generated, by session id.
func (i *Insights) RunningAll(ctx context.Context, source string) (map[string][]string, error) {
	src, err := i.deps.source(source)
	if err != nil {
		return nil, err
	}
	return src.Insights.RunningAll(), nil
}

// Cancel stops the generation of the kind for the session with the id, if one
// is under way. Nothing is stored then.
func (i *Insights) Cancel(ctx context.Context, source, id, kind string) error {
	src, err := i.deps.source(source)
	if err != nil {
		return err
	}
	return src.Insights.Cancel(id, kind)
}

// Status says whether Claude Code can be run, and if not why. A problem is
// remembered for 30 seconds; with recheck claude is looked for afresh. An answer
// that is looked for may take seconds.
func (i *Insights) Status(ctx context.Context, recheck bool) (insights.ClaudeStatus, error) {
	src, err := i.deps.source(SourceClaude)
	if err != nil {
		return insights.ClaudeStatus{}, err
	}
	return src.Insights.Status(ctx, recheck)
}

// Delete removes the insight of the kind, if there is one.
func (i *Insights) Delete(ctx context.Context, source, file, kind string) error {
	src, err := i.deps.source(source)
	if err != nil {
		return err
	}
	return src.Insights.Delete(ctx, file, kind)
}

// ApplySuggestion records what the user took of a suggestion.
func (i *Insights) ApplySuggestion(ctx context.Context, source string, req insights.ApplyRequest) (insights.SuggestionState, error) {
	src, err := i.deps.source(source)
	if err != nil {
		return insights.SuggestionState{}, err
	}
	return src.Insights.ApplySuggestion(ctx, req)
}

// DismissSuggestion drops the suggestion of a session.
func (i *Insights) DismissSuggestion(ctx context.Context, source, file string) (insights.SuggestionState, error) {
	src, err := i.deps.source(source)
	if err != nil {
		return insights.SuggestionState{}, err
	}
	return src.Insights.DismissSuggestion(ctx, file)
}
