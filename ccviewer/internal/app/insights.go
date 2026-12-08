package app

import (
	"context"
	"log"

	"github.com/egoist/mygo"

	"ccviewer/internal/insights"
)

// InsightProgress tells the pages that the generation of an insight started or
// ended. A page that comes later asks Insights.Running or RunningAll.
var InsightProgress = mygo.NewEvent[insights.InsightProgress]("InsightProgress")

// ReportInsightProgress sends the change to every app window; untrusted pages
// get no broadcast. It does not block.
func ReportInsightProgress(p insights.InsightProgress) {
	if err := InsightProgress.Broadcast(p); err != nil {
		log.Printf("reporting the progress of an insight: %v", err)
	}
}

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

// Running returns the kinds being generated for the session with the id.
func (i *Insights) Running(id string) ([]string, error) {
	d, err := i.deps.Get()
	if err != nil {
		return nil, err
	}
	return d.Insights.Running(id)
}

// RunningAll returns the kinds being generated, by session id.
func (i *Insights) RunningAll() (map[string][]string, error) {
	d, err := i.deps.Get()
	if err != nil {
		return nil, err
	}
	return d.Insights.RunningAll(), nil
}

// Cancel stops the generation of the kind for the session with the id, if one
// is under way. Nothing is stored then.
func (i *Insights) Cancel(id, kind string) error {
	d, err := i.deps.Get()
	if err != nil {
		return err
	}
	return d.Insights.Cancel(id, kind)
}

// Status says whether Claude Code can be run, and if not why. A problem is
// remembered for 30 seconds; with recheck claude is looked for afresh. An answer
// that is looked for may take seconds.
func (i *Insights) Status(ctx context.Context, recheck bool) (insights.ClaudeStatus, error) {
	d, err := i.deps.Get()
	if err != nil {
		return insights.ClaudeStatus{}, err
	}
	return d.Insights.Status(ctx, recheck)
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
