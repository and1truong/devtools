//go:build probe

// Command probereport compares what the hostile pages reported and what the
// server saw (the logs of a probe run) with what each probe expects, and prints
// PASS or FAIL per probe and browser (docs/ccweb/02-security.md section 4.2):
//
//	go run -tags probe ./cmd/probereport <sandbox dir>
//
// The sandbox dir is the one `make ccweb-probe` printed (its data/ folder holds
// the logs; a data dir itself is accepted too). It exits 1 when any probe
// failed, and 2 when the logs cannot be read.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"ccweb/internal/probe"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "usage: probereport <sandbox dir>")
		return 2
	}
	dir := args[0]
	if _, err := os.Stat(filepath.Join(dir, probe.ProbesLog)); err != nil {
		dir = filepath.Join(dir, "data")
	}
	read := func(name string) ([]probe.Event, error) {
		f, err := os.Open(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		defer f.Close()
		return probe.ParseLog(f)
	}
	probes, err := read(probe.ProbesLog)
	if err != nil {
		fmt.Fprintf(stderr, "probereport: %s: %v\n", probe.ProbesLog, err)
		return 2
	}
	denials, err := read(probe.DenialsLog)
	if err != nil {
		fmt.Fprintf(stderr, "probereport: %s: %v\n", probe.DenialsLog, err)
		return 2
	}
	verdicts := probe.Evaluate(probes, denials)
	if len(verdicts) == 0 {
		fmt.Fprintln(stderr, "probereport: no probe result in the log: open the hostile artifacts in a browser first")
		return 2
	}
	fmt.Fprint(stdout, probe.Format(verdicts))
	if probe.Failed(verdicts) {
		return 1
	}
	return 0
}
