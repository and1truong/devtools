package transcript

import (
	"slices"
	"time"
)

// IdleGap is the pause from which two entries count as separated by idle time.
const IdleGap = 5 * time.Minute

// HotTurnCost is the cost in USD from which a turn is hot.
const HotTurnCost = 1.0

// Turn is a run of assistant messages between two user messages, with the tool
// results that came back to them.
type Turn struct {
	// User is the index of the user message the turn answers, or -1.
	User int `json:"user"`
	// First and Last are the indexes of the first assistant message and of the
	// last assistant message or tool result, both in the turn.
	First int `json:"first"`
	Last  int `json:"last"`
	// Start (the user message, else the first reply) and End are in Unix
	// milliseconds, 0 when unknown.
	Start      int64 `json:"start"`
	End        int64 `json:"end"`
	DurationMs int64 `json:"durationMs"`
	// Usage is that of this transcript's messages. Cost adds to theirs the
	// cost of the sub-agents their tool calls ran, which is SubagentCost.
	Usage        Usage   `json:"usage"`
	Cost         float64 `json:"cost"`
	SubagentCost float64 `json:"subagentCost"`
	UnknownPrice bool    `json:"unknownPrice,omitempty"`
	Hot          bool    `json:"hot"`
}

// turns splits entries into turns. Only a user message ends one. subagents maps
// a tool use id to the sub-agent that call ran.
func turns(entries []Entry, subagents map[string]*Subagent) []Turn {
	all := []Turn{}
	var current *Turn
	user := -1
	closeTurn := func() {
		if current == nil {
			return
		}
		if current.Start > 0 && current.End > current.Start {
			current.DurationMs = current.End - current.Start
		}
		current.Cost += current.SubagentCost
		// The tolerance absorbs the rounding of summed costs.
		current.Hot = current.Cost >= HotTurnCost-1e-9
		all = append(all, *current)
		current = nil
	}
	for i := range entries {
		e := &entries[i]
		switch {
		case e.isRole(RoleUser):
			closeTurn()
			user = i
		case e.isRole(RoleAssistant):
			if current == nil {
				current = &Turn{User: user, First: i, Start: e.Time}
				if user >= 0 && entries[user].Time > 0 {
					current.Start = entries[user].Time
				}
				user = -1
			}
			current.Last = i
			current.End = max(current.End, e.end())
			m := e.Message
			if m.Usage != nil {
				current.Usage.add(*m.Usage)
			}
			current.Cost += m.Cost
			current.UnknownPrice = current.UnknownPrice || m.UnknownPrice
			for _, x := range m.Blocks {
				if x.Type != BlockToolUse {
					continue
				}
				if sub := subagents[x.ToolUseID]; sub != nil {
					current.SubagentCost += sub.TotalCost
					current.UnknownPrice = current.UnknownPrice || sub.UnknownPrice
				}
			}
		case e.isRole(RoleToolResult) && current != nil:
			current.Last = i
			current.End = max(current.End, e.end())
		}
	}
	closeTurn()
	return all
}

// activity returns the active and the wall time of the entries in milliseconds:
// the sum of the pauses shorter than IdleGap, and the time from first to last.
func activity(entries []Entry) (active, wall int64) {
	var times []int64
	for i := range entries {
		if e := &entries[i]; e.Time > 0 {
			times = append(times, e.Time)
			if e.EndTime > e.Time {
				times = append(times, e.EndTime)
			}
		}
	}
	if len(times) == 0 {
		return 0, 0
	}
	slices.Sort(times)
	for i := 1; i < len(times); i++ {
		if gap := times[i] - times[i-1]; gap < IdleGap.Milliseconds() {
			active += gap
		}
	}
	return active, times[len(times)-1] - times[0]
}
