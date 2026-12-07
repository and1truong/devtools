package transcript

import (
	"cmp"
	"slices"
	"strings"
)

// titleRunes is the longest title taken from a message.
const titleRunes = 120

// eventOrphanResult is the event counted for a tool result that no call of the
// transcript asked for.
const eventOrphanResult = "orphan tool result"

// InsightMarker is the first line of every prompt the app sends for an insight.
// A session starting with it is one of the app's own runs, not the user's
// (docs/plan/03-gap-decisions.md G6).
const InsightMarker = "<!-- ccviewer-insight -->"

// Summary is what the transcript contributes to a session list row
// (docs/plan/03-gap-decisions.md G4).
type Summary struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// FirstPrompt is the first line of the first user message. The app's own
	// insight runs are recognized by it.
	FirstPrompt string `json:"firstPrompt"`
	Cwd         string `json:"cwd"`
	Model       string `json:"model"`
	Msgs        int    `json:"msgs"`
	// Cost is the list figure; CostSub is the part of the computed cost that
	// the sub-agents account for.
	Cost         float64 `json:"cost"`
	CostSub      float64 `json:"costSub"`
	UnknownPrice bool    `json:"unknownPrice"`
	// Times are in Unix milliseconds. Started is 0 without timestamps, where
	// LastActive is the file's modification time.
	Started    int64 `json:"started"`
	LastActive int64 `json:"lastActive"`
	FileMod    int64 `json:"fileMod"`
	Size       int64 `json:"size"`
	Subagents  int   `json:"subagents"`
}

// Summary returns the list data of the session.
func (s *Session) Summary() Summary {
	stats := s.Main.Stats()
	first := s.Main.firstPrompt()
	sum := Summary{
		ID:           s.ID,
		Title:        cmp.Or(s.Main.CustomTitle, s.Main.AITitle, first),
		FirstPrompt:  first,
		Cwd:          s.Main.Cwd,
		Msgs:         stats.Messages,
		Cost:         s.Costs.List,
		CostSub:      s.Costs.Sub,
		UnknownPrice: s.Costs.UnknownPrice,
		Started:      stats.Started,
		LastActive:   stats.LastActive,
		FileMod:      s.ModTime.UnixMilli(),
		Size:         s.Size,
		Subagents:    len(s.Subagents),
	}
	if len(stats.Models) > 0 {
		sum.Model = stats.Models[0].Name
	}
	if sum.LastActive == 0 {
		sum.LastActive = sum.FileMod
	}
	return sum
}

func (t *Transcript) firstPrompt() string {
	for i := range t.Entries {
		e := &t.Entries[i]
		if !e.isRole(RoleUser) {
			continue
		}
		line, _, _ := strings.Cut(strings.TrimSpace(e.Message.Text()), "\n")
		if line = strings.TrimSpace(line); line == "" {
			continue // an image without words
		}
		if runes := []rune(line); len(runes) > titleRunes {
			line = string(runes[:titleRunes])
		}
		return line
	}
	return ""
}

// Count is a name and how often it occurred.
type Count struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ModelStats is the use of one model. Switches counts the times the
// conversation changed to it, its first use included.
type ModelStats struct {
	Name     string  `json:"name"`
	Switches int     `json:"switches"`
	Messages int     `json:"messages"`
	Usage    Usage   `json:"usage"`
	Cost     float64 `json:"cost"`
}

// Stats are the figures of one transcript, without its sub-agents (spec 02b
// sections 9.3-9.7). Lists are ordered by use, the most used first.
type Stats struct {
	// Messages counts the user and the assistant messages.
	Messages       int   `json:"messages"`
	ToolCalls      int   `json:"toolCalls"`
	ToolErrors     int   `json:"toolErrors"`
	FailedRequests int   `json:"failedRequests"`
	ThinkingBlocks int   `json:"thinkingBlocks"`
	Started        int64 `json:"started"`
	LastActive     int64 `json:"lastActive"`
	// ActiveMs adds up the pauses shorter than IdleGap; WallMs is the time
	// from the first entry to the last.
	ActiveMs int64        `json:"activeMs"`
	WallMs   int64        `json:"wallMs"`
	Usage    Usage        `json:"usage"`
	Tools    []Count      `json:"tools"`
	Models   []ModelStats `json:"models"`
	// Efforts counts the changes to each thinking level.
	Efforts     []Count `json:"efforts"`
	StopReasons []Count `json:"stopReasons"`
	Events      []Count `json:"events"`
}

// Stats computes the figures of the transcript.
func (t *Transcript) Stats() Stats {
	var s Stats
	tools, efforts, stops, events := map[string]int{}, map[string]int{}, map[string]int{}, map[string]int{}
	for name, n := range t.LineEvents {
		events[name] += n
	}
	models := map[string]*ModelStats{}
	lastUse := map[string]int{}
	model, effort := "", ""
	for i := range t.Entries {
		e := &t.Entries[i]
		if e.Time > 0 {
			if s.Started == 0 || e.Time < s.Started {
				s.Started = e.Time
			}
			s.LastActive = max(s.LastActive, e.end())
		}
		switch e.Type {
		case EntryCompaction:
			events["compaction"]++
		case EntryNotification:
			events[e.Notification.Kind]++
		}
		m := e.Message
		if m == nil {
			continue
		}
		if m.Role == RoleUser || m.Role == RoleAssistant {
			s.Messages++
		}
		for _, x := range m.Blocks {
			switch x.Type {
			case BlockToolUse:
				s.ToolCalls++
				tools[x.Name]++
			case BlockToolResult:
				if x.IsError {
					s.ToolErrors++
				}
				if t.calls[x.ToolUseID] == nil {
					events[eventOrphanResult]++
				}
			case BlockThinking:
				s.ThinkingBlocks++
			}
		}
		if m.Role != RoleAssistant {
			continue
		}
		if m.APIError {
			s.FailedRequests++
		}
		if m.StopReason != "" {
			stops[m.StopReason]++
		}
		if m.Effort != "" && m.Effort != effort {
			effort = m.Effort
			efforts[effort]++
		}
		if m.Usage != nil {
			s.Usage.add(*m.Usage)
		}
		if m.Model == "" || m.Model == syntheticModel {
			continue
		}
		stat := models[m.Model]
		if stat == nil {
			stat = &ModelStats{Name: m.Model}
			models[m.Model] = stat
		}
		if m.Model != model {
			model = m.Model
			stat.Switches++
		}
		stat.Messages++
		lastUse[m.Model] = i
		if m.Usage != nil {
			stat.Usage.add(*m.Usage)
		}
		stat.Cost += m.Cost
	}
	s.ActiveMs, s.WallMs = activity(t.Entries)
	s.Tools, s.Efforts, s.StopReasons, s.Events = counts(tools), counts(efforts), counts(stops), counts(events)
	s.Models = []ModelStats{}
	for _, stat := range models {
		s.Models = append(s.Models, *stat)
	}
	// Of models used equally often, the one used last comes first.
	slices.SortFunc(s.Models, func(a, b ModelStats) int {
		return cmp.Or(cmp.Compare(b.Messages, a.Messages), cmp.Compare(lastUse[b.Name], lastUse[a.Name]))
	})
	return s
}

// counts orders a tally by count, then name. It is never nil: the app sends it
// as a JSON array.
func counts(tally map[string]int) []Count {
	list := []Count{}
	for name, n := range tally {
		list = append(list, Count{Name: name, Count: n})
	}
	slices.SortFunc(list, func(a, b Count) int {
		return cmp.Or(cmp.Compare(b.Count, a.Count), cmp.Compare(a.Name, b.Name))
	})
	return list
}
