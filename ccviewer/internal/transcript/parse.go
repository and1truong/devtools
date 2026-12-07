// Package transcript turns Claude Code session transcripts (JSONL files and
// their sub-agent files) into a session model: normalized entries, turns,
// sub-agents, statistics and cost (docs/plan/03-gap-decisions.md G1-G3).
//
// The format is undocumented, so the parser is lenient: unknown line types and
// fields are ignored, a field of an unexpected type is left empty, and a line
// that is not a JSON object is counted and skipped. Files are only ever opened
// for reading.
package transcript

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"time"
)

// ParserVersion changes whenever the same file would give a different result,
// so that cached summaries are rebuilt.
const ParserVersion = 2

// maxLineBytes is the longest line that is parsed; a longer one is skipped and
// counted as bad.
const maxLineBytes = 64 << 20

// Transcript is one parsed JSONL file.
type Transcript struct {
	Entries []Entry
	// CustomTitle is the user's /rename in Claude Code; AITitle is the title
	// Claude Code generated. The last line of each kind wins.
	CustomTitle string
	AITitle     string
	// StartCwd is the first working directory seen and Cwd the last.
	StartCwd string
	Cwd      string
	Branch   string
	// RecordedCost is the last cost-state total, or 0.
	RecordedCost float64
	// BadLines counts the lines that were skipped: not a JSON object, or
	// longer than 64 MiB.
	BadLines int
	// LineEvents counts the lines that are events without being entries.
	LineEvents map[string]int

	// calls and results hold the tool_use and tool_result blocks by tool use
	// id. A result is not always next to its call.
	calls   map[string]*Block
	results map[string]*Block
}

// rawLine holds the fields that are read from a line, whatever its type.
type rawLine struct {
	Type              string          `json:"type"`
	Subtype           string          `json:"subtype"`
	Level             string          `json:"level"`
	UUID              string          `json:"uuid"`
	ParentUUID        string          `json:"parentUuid"`
	Timestamp         string          `json:"timestamp"`
	Cwd               string          `json:"cwd"`
	GitBranch         string          `json:"gitBranch"`
	IsMeta            bool            `json:"isMeta"`
	IsCompactSummary  bool            `json:"isCompactSummary"`
	IsAPIErrorMessage bool            `json:"isApiErrorMessage"`
	Effort            string          `json:"effort"`
	PerTurnEffort     string          `json:"perTurnEffort"`
	TurnOrigin        string          `json:"turnOrigin"`
	DurationMs        int64           `json:"durationMs"`
	CustomTitle       string          `json:"customTitle"`
	AITitle           string          `json:"aiTitle"`
	TotalCostUSD      *float64        `json:"totalCostUSD"`
	Origin            json.RawMessage `json:"origin"`
	Message           json.RawMessage `json:"message"`
	Content           json.RawMessage `json:"content"`
	ToolUseResult     json.RawMessage `json:"toolUseResult"`
	Attachment        json.RawMessage `json:"attachment"`
	CompactMetadata   json.RawMessage `json:"compactMetadata"`
}

// decode unmarshals data into v. A value of an unexpected type leaves its field
// empty and keeps the rest; so does data that is missing altogether.
func decode(data []byte, v any) error {
	if len(data) == 0 {
		return nil
	}
	err := json.Unmarshal(data, v)
	var mismatch *json.UnmarshalTypeError
	if errors.As(err, &mismatch) {
		return nil
	}
	return err
}

// Parse reads a transcript. It fails only when reading fails.
func Parse(r io.Reader) (*Transcript, error) {
	b := newBuilder()
	tooLong, err := forEachLine(r, maxLineBytes, b.line)
	if err != nil {
		return nil, err
	}
	b.t.BadLines += tooLong
	return b.finish(), nil
}

// forEachLine calls fn for every line of at most max bytes, without its line
// ending, and returns the number of longer lines, which it skips without
// holding them in memory. fn must not keep the slice.
func forEachLine(r io.Reader, max int, fn func([]byte)) (tooLong int, err error) {
	br := bufio.NewReaderSize(r, 64<<10)
	var line []byte
	skipping := false
	for {
		chunk, err := br.ReadSlice('\n')
		if err != nil && err != bufio.ErrBufferFull && err != io.EOF {
			return tooLong, err
		}
		complete := err != bufio.ErrBufferFull
		if complete {
			chunk = bytes.TrimSuffix(bytes.TrimSuffix(chunk, []byte("\n")), []byte("\r"))
		}
		if !skipping {
			// One more byte than max may be the "\r" of a line ending.
			if len(line)+len(chunk) > max+1 || (complete && len(line)+len(chunk) > max) {
				skipping, line = true, nil
				tooLong++
			} else {
				line = append(line, chunk...)
			}
		}
		if complete {
			if !skipping && len(line) > 0 {
				fn(line)
			}
			line, skipping = line[:0], false
		}
		if err == io.EOF {
			return tooLong, nil
		}
	}
}

// fileState is what the file looked like when it was opened.
type fileState struct {
	size    int64
	modTime time.Time
}

// parseFile parses the regular file at path, opened read-only. A symbolic link
// is not followed.
func parseFile(path string) (*Transcript, fileState, error) {
	var state fileState
	info, err := os.Lstat(path)
	if err != nil {
		return nil, state, err
	}
	// Checked before opening: opening a named pipe would block.
	if !info.Mode().IsRegular() {
		return nil, state, fmt.Errorf("%s is not a regular file: %w", path, fs.ErrInvalid)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, state, err
	}
	defer f.Close()
	if info, err = f.Stat(); err != nil {
		return nil, state, err
	}
	state = fileState{size: info.Size(), modTime: info.ModTime()}
	t, err := Parse(f)
	if err != nil {
		return nil, state, fmt.Errorf("read %s: %w", path, err)
	}
	return t, state, nil
}
