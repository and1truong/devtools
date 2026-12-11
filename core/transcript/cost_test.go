package transcript

import (
	"regexp"
	"testing"
)

func TestPriceTable(t *testing.T) {
	// A million tokens of input, output and cache reads each, per model
	// (docs/plan/03-gap-decisions.md G2).
	for _, test := range []struct {
		model                    string
		input, output, cacheRead float64
	}{
		{"claude-fable-5-2", 8, 40, 0.20},
		{"claude-mythos-5-2", 8, 40, 0.20},
		{"claude-fable-5-1", 10, 50, 0.25},
		{"claude-mythos-5-1", 10, 50, 0.25},
		{"claude-fable-5", 10, 50, 1.00},
		{"claude-mythos-5", 10, 50, 1.00},
		{"claude-opus-5-5", 4, 20, 0.20},
		{"claude-opus-5-5[1m]", 4, 20, 0.20},
		{"claude-opus-5", 5, 25, 0.50},
		{"claude-opus-4-8", 5, 25, 0.50},
		{"claude-opus-4-7", 5, 25, 0.50},
		{"claude-opus-4-6", 5, 25, 0.50},
		{"claude-opus-4-6[1m]", 5, 25, 0.50},
		{"claude-sonnet-5-5-20260901[1m]", 2, 10, 0.10},
		{"claude-sonnet-5-5", 2, 10, 0.10},
		{"claude-sonnet-5", 2, 10, 0.20},
		{"claude-sonnet-4-6", 3, 15, 0.30},
		{"claude-haiku-4-5-20251001", 1, 5, 0.10},
	} {
		for usage, want := range map[Usage]float64{
			{Input: 1e6}:     test.input,
			{Output: 1e6}:    test.output,
			{CacheRead: 1e6}: test.cacheRead,
		} {
			if got, known := Price(test.model, usage); !known || !near(got, want) {
				t.Errorf("%s %+v = %v (known %v), want %v", test.model, usage, got, known, want)
			}
		}
	}
	// A model is priced only under its own id: never as a neighbour.
	for _, model := range []string{
		"", "claude", "claude-opus-3", "gpt-x", syntheticModel,
		"claude-opus-5-7", "claude-sonnet-5-5-x", "claude-sonnet-5-5-2026090",
		"claude-sonnet-5-5[1m]-x", "xclaude-sonnet-5-5",
	} {
		if got, known := Price(model, Usage{Input: 1e6}); known || got != 0 {
			t.Errorf("%q = %v, known %v", model, got, known)
		}
	}
}

func TestCacheWritePrices(t *testing.T) {
	for name, test := range map[string]struct {
		raw  rawUsage
		want float64
	}{
		"no breakdown": {rawUsage{CacheCreation: 1e6}, 4 * 1.25},
		"5 minutes":    {usageWithBreakdown(1e6, 1e6, 0), 4 * 1.25},
		"1 hour":       {usageWithBreakdown(1e6, 0, 1e6), 4 * 2},
		"both":         {usageWithBreakdown(2e6, 1e6, 1e6), 4*1.25 + 4*2},
		"partial":      {usageWithBreakdown(2e6, 0, 1e6), 4*1.25 + 4*2},
		"total absent": {usageWithBreakdown(0, 1e6, 1e6), 4*1.25 + 4*2},
	} {
		if got, _ := Price("claude-opus-5-5", test.raw.usage()); !near(got, test.want) {
			t.Errorf("%s = %v, want %v", name, got, test.want)
		}
	}
}

func usageWithBreakdown(total, write5m, write1h int64) rawUsage {
	r := rawUsage{CacheCreation: total}
	r.Breakdown.Ephemeral5m, r.Breakdown.Ephemeral1h = write5m, write1h
	return r
}

func TestHaikuLongPrompt(t *testing.T) {
	// Input and cache tokens together decide the tier.
	short := Usage{Input: 40000, CacheRead: 50000, CacheWrite: 10000, Output: 1000}
	long := short
	long.Input++
	for usage, want := range map[Usage]float64{
		short: (40000*0.1 + 1000*0.5 + 50000*0.01 + 10000*0.1*1.25) / 1e6,
		long:  (40001*0.5 + 1000*2.5 + 50000*0.05 + 10000*0.5*1.25) / 1e6,
	} {
		if got, _ := Price("claude-haiku-5-5", usage); !near(got, want) {
			t.Errorf("%+v = %v, want %v", usage, got, want)
		}
	}
}

func TestHotFromOneDollar(t *testing.T) {
	reply := func(cost float64) Entry {
		return Entry{Type: EntryMessage, Message: &Message{Role: RoleAssistant, Cost: cost}}
	}
	question := Entry{Type: EntryMessage, Message: &Message{Role: RoleUser}}
	var entries []Entry
	// Ten replies of $0.10 add up to just under 1 in floating point.
	for range 10 {
		entries = append(entries, reply(0.1))
	}
	entries = append(entries, question, reply(0.999), question, question)
	got := turns(entries, nil)
	if len(got) != 2 || !got[0].Hot || got[1].Hot || got[0].User != -1 || got[1].User != 10 {
		t.Errorf("turns = %+v", got)
	}
}

func TestIdleGapIsNotActive(t *testing.T) {
	gap := IdleGap.Milliseconds()
	at := func(times ...int64) []Entry {
		var entries []Entry
		for _, time := range times {
			entries = append(entries, Entry{Time: time})
		}
		return entries
	}
	// A pause of exactly five minutes is idle; entries out of order are fine.
	active, wall := activity(at(1000, 1000+gap, 1000+2*gap-1, 0, 500))
	if active != 500+gap-1 || wall != 2*gap+499 {
		t.Errorf("active %d, wall %d", active, wall)
	}
}

func TestCacheVersion(t *testing.T) {
	data := PriceData()
	version := CacheVersion(data)
	if !regexp.MustCompile(`^\d+/[0-9a-f]{12}$`).MatchString(version) || version != CacheVersion(PriceData()) {
		t.Errorf("version = %q", version)
	}
	data[0] = ' '
	if CacheVersion(data) == version {
		t.Error("other prices have the same version")
	}
	if PriceData()[0] != '{' {
		t.Error("the embedded table was changed through its copy")
	}
}
