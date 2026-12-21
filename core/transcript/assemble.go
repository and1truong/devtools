package transcript

import "time"

// SourceMeta is what a source other than a Claude Code file records about a
// transcript alongside its entries.
type SourceMeta struct {
	ID           string
	CustomTitle  string
	AITitle      string
	StartCwd     string
	Cwd          string
	Branch       string
	RecordedCost float64
	BadLines     int
	LineEvents   map[string]int
	// Size and ModTime stand in for those of a file, for the list row and for
	// the staleness of an insight.
	Size    int64
	ModTime time.Time
}

// Assemble builds a transcript from entries normalized by a source other than
// a Claude Code file, as Parse does: it pairs tool calls with their results,
// marks the inline entries and prices the messages.
func Assemble(entries []Entry, meta SourceMeta) *Transcript {
	events := meta.LineEvents
	if events == nil {
		events = map[string]int{}
	}
	t := &Transcript{
		Entries:      entries,
		CustomTitle:  meta.CustomTitle,
		AITitle:      meta.AITitle,
		StartCwd:     meta.StartCwd,
		Cwd:          meta.Cwd,
		Branch:       meta.Branch,
		RecordedCost: meta.RecordedCost,
		BadLines:     meta.BadLines,
		LineEvents:   events,
	}
	t.pair()
	for i := range t.Entries {
		t.Entries[i].Inline = t.Entries[i].inline()
		m := t.Entries[i].Message
		if m == nil || m.Usage == nil || m.Model == syntheticModel {
			continue
		}
		cost, known := Price(m.Model, *m.Usage)
		m.Cost = cost
		m.UnknownPrice = !known && !m.Usage.isZero()
	}
	return t
}

// NewSession builds a session from its main transcript and the sub-agents
// already loaded, linking the sub-agents to the tool calls that ran them and
// pricing everything as Load does.
func NewSession(id string, size int64, modTime time.Time, main *Transcript, subagents []*Subagent) *Session {
	s := &Session{ID: id, Size: size, ModTime: modTime, Main: main, Subagents: subagents}
	s.link()
	s.price()
	return s
}
