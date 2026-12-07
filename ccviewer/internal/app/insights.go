package app

import (
	"context"

	"ccviewer/internal/insights"
)

// Insights gives the pages the summaries and learnings of sessions, made with
// the Claude Code CLI. A file is the path of a transcript relative to the
// sessions root.
type Insights struct {
	deps *Holder
}

// NewInsights returns the service.
func NewInsights(deps *Holder) *Insights { return &Insights{deps: deps} }

// Get returns the insights of a session and the kinds there are.
func (i *Insights) Get(ctx context.Context, file string) (insights.InsightList, error) {
	d, err := i.deps.Get()
	if err != nil {
		return insights.InsightList{}, err
	}
	return d.Insights.Get(ctx, file)
}

// Create generates the insight of the kind, which takes up to 5 minutes, and
// returns it. Giving the call up stops it and stores nothing.
func (i *Insights) Create(ctx context.Context, file, kind string) (insights.Insight, error) {
	d, err := i.deps.Get()
	if err != nil {
		return insights.Insight{}, err
	}
	return d.Insights.Create(ctx, file, kind)
}

// Delete removes the insight of the kind, if there is one.
func (i *Insights) Delete(ctx context.Context, file, kind string) error {
	d, err := i.deps.Get()
	if err != nil {
		return err
	}
	return d.Insights.Delete(ctx, file, kind)
}

// ApplySuggestion records what the user took of a suggestion.
func (i *Insights) ApplySuggestion(ctx context.Context, req insights.ApplyRequest) (insights.SuggestionState, error) {
	d, err := i.deps.Get()
	if err != nil {
		return insights.SuggestionState{}, err
	}
	return d.Insights.ApplySuggestion(ctx, req)
}

// DismissSuggestion drops the suggestion of a session.
func (i *Insights) DismissSuggestion(ctx context.Context, file string) (insights.SuggestionState, error) {
	d, err := i.deps.Get()
	if err != nil {
		return insights.SuggestionState{}, err
	}
	return d.Insights.DismissSuggestion(ctx, file)
}
