package transcript

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// idPattern is the form of a session or agent id (spec 01 line 29). It keeps
// dots out of the app routes built from one.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`)

// ValidID reports whether id can be a session id.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Session is a session transcript with its sub-agents.
type Session struct {
	ID string
	// Size and ModTime are those of the session file when it was read.
	Size    int64
	ModTime time.Time
	Main    *Transcript
	// Subagents holds every sub-agent of the session, nested ones included,
	// in the order they started.
	Subagents []*Subagent
	// UnreadableSubagents counts the sub-agent files that could not be read.
	UnreadableSubagents int
	Costs               Costs

	byToolUse map[string]*Subagent
}

// Subagent is a child transcript.
type Subagent struct {
	AgentID string
	// ToolUseID is the call that ran the sub-agent, "" when unlinked.
	// ParentID is the agent that made the call, "" for the session itself.
	ToolUseID string
	ParentID  string
	// AgentType and Description are those the call asked for.
	AgentType   string
	Description string
	Transcript  *Transcript
	// Cost is that of its own messages; TotalCost adds the sub-agents it ran.
	Cost      float64
	TotalCost float64
	// UnknownPrice reports a model without a price, here or further down.
	UnknownPrice bool
}

// Costs are in USD (docs/plan/03-gap-decisions.md G3).
type Costs struct {
	Main     float64 `json:"main"`
	Sub      float64 `json:"sub"`
	Recorded float64 `json:"recorded"`
	// List is the figure of the session list and of the overview: the higher
	// of Main and Recorded. Sub-agents are not added to it.
	List         float64 `json:"list"`
	UnknownPrice bool    `json:"unknownPrice"`
}

// Load reads the session file at path, which ends in ".jsonl", and the files in
// its sub-agents directory. Nothing is written. A missing session file is
// reported as fs.ErrNotExist.
func Load(path string) (*Session, error) {
	id, ok := strings.CutSuffix(filepath.Base(path), ".jsonl")
	if !ok || !ValidID(id) {
		return nil, errors.New("not a session file")
	}
	main, state, err := parseFile(path)
	if err != nil {
		return nil, err
	}
	s := &Session{ID: id, Size: state.size, ModTime: state.modTime, Main: main}
	s.loadSubagents(strings.TrimSuffix(path, ".jsonl"))
	s.link()
	s.price()
	return s, nil
}

// loadSubagents reads <sessionDir>/subagents/agent-<agentId>.jsonl. Symbolic
// links are not followed.
func (s *Session) loadSubagents(sessionDir string) {
	dir := filepath.Join(sessionDir, "subagents")
	for _, d := range []string{sessionDir, dir} {
		info, err := os.Lstat(d)
		if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
			return
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		s.UnreadableSubagents++
		return
	}
	for _, f := range files {
		name, ok := strings.CutSuffix(f.Name(), ".jsonl")
		if !ok || !f.Type().IsRegular() {
			continue
		}
		agentID, ok := strings.CutPrefix(name, "agent-")
		if !ok || !ValidID(agentID) {
			continue
		}
		t, _, err := parseFile(filepath.Join(dir, f.Name()))
		if err != nil {
			s.UnreadableSubagents++
			continue
		}
		s.Subagents = append(s.Subagents, &Subagent{AgentID: agentID, Transcript: t})
	}
	slices.SortStableFunc(s.Subagents, func(a, b *Subagent) int {
		return cmp.Compare(firstTime(a.Transcript.Entries), firstTime(b.Transcript.Entries))
	})
}

func firstTime(entries []Entry) int64 {
	for i := range entries {
		if entries[i].Time > 0 {
			return entries[i].Time
		}
	}
	return 0
}

// link attaches each sub-agent to the tool call whose result names its agent
// id: first the calls of the session, then those of the sub-agents.
func (s *Session) link() {
	s.byToolUse = map[string]*Subagent{}
	byAgent := map[string]*Subagent{}
	for _, a := range s.Subagents {
		byAgent[a.AgentID] = a
	}
	attach := func(parentID string, t *Transcript) {
		calls := map[string]*Block{}
		for i := range t.Entries {
			m := t.Entries[i].Message
			if m == nil {
				continue
			}
			for j := range m.Blocks {
				x := &m.Blocks[j]
				switch x.Type {
				case BlockToolUse:
					calls[x.ToolUseID] = x
				case BlockToolResult:
					a := byAgent[x.AgentID]
					if a == nil || a.ToolUseID != "" || a.AgentID == parentID || x.ToolUseID == "" || s.byToolUse[x.ToolUseID] != nil {
						continue
					}
					a.ToolUseID, a.ParentID = x.ToolUseID, parentID
					s.byToolUse[x.ToolUseID] = a
					if call := calls[x.ToolUseID]; call != nil {
						var input struct {
							Type        string `json:"subagent_type"`
							Description string `json:"description"`
						}
						decode(call.Input, &input)
						a.AgentType, a.Description = input.Type, input.Description
					}
				}
			}
		}
	}
	attach("", s.Main)
	for _, a := range s.Subagents {
		attach(a.AgentID, a.Transcript)
	}
}

func (s *Session) price() {
	children := map[string][]*Subagent{}
	for _, a := range s.Subagents {
		a.Cost, a.UnknownPrice = cost(a.Transcript.Entries)
		s.Costs.Sub += a.Cost
		s.Costs.UnknownPrice = s.Costs.UnknownPrice || a.UnknownPrice
		if a.ParentID != "" {
			children[a.ParentID] = append(children[a.ParentID], a)
		}
	}
	// visited stops a loop of agents naming each other.
	var total func(a *Subagent, visited map[*Subagent]bool) (float64, bool)
	total = func(a *Subagent, visited map[*Subagent]bool) (float64, bool) {
		visited[a] = true
		sum, unknown := cost(a.Transcript.Entries)
		for _, child := range children[a.AgentID] {
			if !visited[child] {
				c, u := total(child, visited)
				sum, unknown = sum+c, unknown || u
			}
		}
		return sum, unknown
	}
	for _, a := range s.Subagents {
		a.TotalCost, a.UnknownPrice = total(a, map[*Subagent]bool{})
	}
	main, unknown := cost(s.Main.Entries)
	s.Costs.Main = main
	s.Costs.UnknownPrice = s.Costs.UnknownPrice || unknown
	s.Costs.Recorded = s.Main.RecordedCost
	s.Costs.List = max(s.Costs.Main, s.Costs.Recorded)
}

func cost(entries []Entry) (sum float64, unknown bool) {
	for i := range entries {
		if m := entries[i].Message; m != nil {
			sum += m.Cost
			unknown = unknown || m.UnknownPrice
		}
	}
	return sum, unknown
}

// Subagent returns the sub-agent the tool call ran, or nil.
func (s *Session) Subagent(toolUseID string) *Subagent { return s.byToolUse[toolUseID] }

// Unlinked returns the sub-agents no tool call is known to have run.
func (s *Session) Unlinked() []*Subagent {
	var unlinked []*Subagent
	for _, a := range s.Subagents {
		if a.ToolUseID == "" {
			unlinked = append(unlinked, a)
		}
	}
	return unlinked
}

// Turns returns the turns of t, the session's own transcript or that of one of
// its sub-agents, with the cost of the sub-agents their calls ran.
func (s *Session) Turns(t *Transcript) []Turn { return turns(t.Entries, s.byToolUse) }
