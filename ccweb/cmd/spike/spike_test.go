package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestServerRoutingAndHeaders runs the same checks as -selfcheck against a
// server on a free loopback port, with results in a temp dir.
func TestServerRoutingAndHeaders(t *testing.T) {
	run, err := start(0, false, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(run.stop)
	var out bytes.Buffer
	c := newChecker(run, &out)
	c.runAll()
	if c.failed > 0 {
		t.Fatalf("%d checks failed:\n%s", c.failed, out.String())
	}
	if c.passed < 80 {
		t.Fatalf("only %d checks ran, expected at least 80", c.passed)
	}
}

func TestBrowserOf(t *testing.T) {
	for ua, want := range map[string]string{
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Safari/605.1.15": "safari",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36": "chrome",
		"Mozilla/5.0 (Macintosh; Intel Mac OS X 10.15; rv:132.0) Gecko/20100101 Firefox/132.0":                                  "firefox",
		"Mozilla/5.0 (Macintosh) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 Edg/130.0.0.0":           "edge",
		"Go-http-client/1.1": "go",
		"curl/8.0":           "other",
		"":                   "other",
	} {
		if got := browserOf(ua); got != want {
			t.Errorf("browserOf(%q) = %q, want %q", ua, got, want)
		}
	}
}

func TestCleanResultAndProbe(t *testing.T) {
	if got := cleanResult("a\nb\x00c"); got != "a b c" {
		t.Errorf("cleanResult = %q", got)
	}
	if got := cleanResult(strings.Repeat("x", 900)); len(got) != 500 {
		t.Errorf("cleanResult length = %d", len(got))
	}
	for in, want := range map[string]string{"S1-load.frame": "S1-load.frame", "": "unnamed", "a b": "unnamed", "x/y": "unnamed"} {
		if got := cleanProbe(in); got != want {
			t.Errorf("cleanProbe(%q) = %q, want %q", in, got, want)
		}
	}
}

// The default listener is IPv4 loopback only (WR1).
func TestListensOnLoopbackOnly(t *testing.T) {
	run, err := start(0, false, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(run.stop)
	for _, l := range run.lns {
		if err := mustBeLoopback(l); err != nil {
			t.Error(err)
		}
		if !strings.HasPrefix(l.Addr().String(), "127.0.0.1:") {
			t.Errorf("listener on %s", l.Addr())
		}
	}
}
