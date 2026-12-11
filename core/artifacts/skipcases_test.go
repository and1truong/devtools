package artifacts

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The browser's upload (ccweb/frontend/src/upload.ts) decides what to send by
// the rule of skippedPart that needs no list of names: hidden names and
// node_modules directories. Both read core/testdata/skip-cases.json, so that the
// two cannot drift apart. A node_modules that is a file is no directory to skip,
// which is the last case.
func TestSkipCases(t *testing.T) {
	data, err := os.ReadFile("../testdata/skip-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		Cases []struct {
			Path string
			Dir  bool
			Part string
		}
	}
	dec := json.NewDecoder(strings.NewReader(string(data)))
	if err := dec.Decode(&table); err != nil {
		t.Fatal(err)
	}
	var skipped, taken, dirs int
	for _, c := range table.Cases {
		if got := skippedPart(c.Path, c.Dir); got != c.Part {
			t.Errorf("skippedPart(%q, dir=%v) = %q, the table says %q", c.Path, c.Dir, got, c.Part)
		}
		if c.Part == "" {
			taken++
		} else {
			skipped++
		}
		if c.Dir {
			dirs++
		}
	}
	// An empty or one-sided table would pass anything.
	if len(table.Cases) < 30 || skipped < 10 || taken < 10 || dirs < 5 {
		t.Errorf("the table is too small: %d cases, %d skipped, %d taken, %d directories", len(table.Cases), skipped, taken, dirs)
	}
}
