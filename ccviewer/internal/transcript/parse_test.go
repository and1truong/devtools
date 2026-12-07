package transcript

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

// repeated yields one byte n times, so that a huge line needs no huge string.
type repeated struct {
	b byte
	n int
}

func (r *repeated) Read(p []byte) (int, error) {
	if r.n == 0 {
		return 0, io.EOF
	}
	n := min(len(p), r.n)
	for i := range p[:n] {
		p[i] = r.b
	}
	r.n -= n
	return n, nil
}

func TestParseSkipsALineOver64MiB(t *testing.T) {
	// The long line is valid JSON: only its length keeps it out.
	r := io.MultiReader(
		strings.NewReader(`{"type":"user","uuid":"1","message":{"content":"before"}}`+"\n"),
		strings.NewReader(`{"type":"user","uuid":"2","message":{"content":"`),
		&repeated{'a', 70 << 20},
		strings.NewReader(`"}}`+"\n"),
		strings.NewReader(`{"type":"user","uuid":"3","message":{"content":"after"}}`),
	)
	got, err := Parse(r)
	if err != nil {
		t.Fatal(err)
	}
	if got.BadLines != 1 || len(got.Entries) != 2 || got.Entries[0].ID != "1" || got.Entries[1].ID != "3" {
		t.Errorf("bad %d, entries %d", got.BadLines, len(got.Entries))
	}
}

func TestForEachLine(t *testing.T) {
	// Longer than the reader's buffer, so that a line arrives in pieces.
	const limit = 100 << 10
	exact, over := strings.Repeat("x", limit), strings.Repeat("y", limit+1)
	for name, test := range map[string]struct {
		input   string
		lines   []string
		tooLong int
	}{
		"empty":             {"", nil, 0},
		"no final newline":  {"a\nb", []string{"a", "b"}, 0},
		"blank lines":       {"\n\na\n\n", []string{"a"}, 0},
		"at the limit":      {exact + "\n" + exact + "\r\n" + exact, []string{exact, exact, exact}, 0},
		"over the limit":    {over + "\na\n" + over + "\r\nb\n" + over, []string{"a", "b"}, 3},
		"far over at start": {strings.Repeat(over, 3) + "\nb\n", []string{"b"}, 1},
	} {
		var lines []string
		tooLong, err := forEachLine(strings.NewReader(test.input), limit, func(l []byte) { lines = append(lines, string(l)) })
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(lines, test.lines) || tooLong != test.tooLong {
			t.Errorf("%s: %d lines, %d too long; want %d and %d", name, len(lines), tooLong, len(test.lines), test.tooLong)
		}
	}
}

func TestParseReportsAReadError(t *testing.T) {
	broken := errors.New("disk")
	if _, err := Parse(iotest.ErrReader(broken)); !errors.Is(err, broken) {
		t.Errorf("err = %v", err)
	}
}

func TestLinesOfAnUnexpectedShape(t *testing.T) {
	input := strings.Join([]string{
		`{"type":"user","uuid":"1","message":"not an object"}`,
		`{"type":"user","uuid":"2","message":{"content":42}}`,
		`{"type":"assistant","uuid":"3","message":{"id":7,"content":[1,{"type":"text","text":"kept"}],"usage":"none"}}`,
		`{"type":"system","uuid":"4","content":{"nested":true},"timestamp":"yesterday"}`,
		`{"type":"attachment","uuid":"5","attachment":[]}`,
		`{"type":"cost-state","totalCostUSD":"free"}`,
		`{"type":9}`,
		`{}`,
		`"text"`,
		`{"type":"user"`,
	}, "\n")
	got, err := Parse(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"assistant", "note:system"}; !slices.Equal(outline(got.Entries), want) {
		t.Fatalf("entries = %v", outline(got.Entries))
	}
	if text := got.Entries[0].Message.Text(); text != "kept" || got.Entries[1].Time != 0 {
		t.Errorf("text %q, time %d", text, got.Entries[1].Time)
	}
	if got.BadLines != 2 || got.RecordedCost != 0 {
		t.Errorf("bad %d, recorded %v", got.BadLines, got.RecordedCost)
	}
}

func TestUsageOfAMessageIsItsLargest(t *testing.T) {
	line := func(uuid, output string) string {
		return `{"type":"assistant","uuid":"` + uuid + `","message":{"id":"m","model":"claude-sonnet-5-5","content":[],"usage":{"output_tokens":` + output + `}}}`
	}
	got, err := Parse(strings.NewReader(line("1", "10") + "\n" + line("2", "900") + "\n" + line("3", "5")))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 1 || got.Entries[0].Message.Usage.Output != 900 {
		t.Errorf("entries = %+v", got.Entries)
	}
}
