//go:build probe

package main

import (
	"context"
	"fmt"
	"net/http"
	"path/filepath"

	"devtools/core/appcore"

	"ccweb/internal/probe"
)

// setupProbe is the probe build's (make ccweb-probe-build): it seeds the
// hostile artifacts of CCWEB_PROBE_SEED into the artifact store and returns the
// recorder to put around the server (docs/ccweb/02-security.md section 4.2).
func setupProbe(ctx context.Context, h host, deps *appcore.Deps, dataDir string, port int) (func(http.Handler) http.Handler, func(), error) {
	seed := h.getenv("CCWEB_PROBE_SEED")
	if seed == "" {
		return nil, nil, userError("the probe build needs CCWEB_PROBE_SEED=<folder of the hostile artifacts> (ccweb/testdata/hostile)")
	}
	rec, err := probe.New(dataDir, port, h.stdout, h.now)
	if err != nil {
		return nil, nil, fmt.Errorf("probe logs: %w", err)
	}
	targets, err := probe.Seed(ctx, deps, port, seed)
	if err != nil {
		rec.Close()
		return nil, nil, err
	}
	rec.SetTargets(targets)
	fmt.Fprintf(h.stdout, "ccweb probe build: recording to %s and %s\n", filepath.Join(dataDir, probe.ProbesLog), filepath.Join(dataDir, probe.DenialsLog))
	// No token: these are the app's own routes, which need the signed-in browser.
	fmt.Fprintf(h.stdout, "probe: in each browser, signed in, open %s/artifacts/%s (HTML) and %s/artifacts/%s (TSX);\n",
		targets.AppOrigin, targets.HTML.ID, targets.AppOrigin, targets.TSX.ID)
	fmt.Fprintln(h.stdout, "probe: the page runs by itself, then click its button once; \"done\" lines appear here.")
	fmt.Fprintln(h.stdout, "probe: then \"Open in new window\" of each (PW15), and run make ccweb-probe-report SANDBOX=<the directory above>.")
	return rec.Wrap, func() { rec.Close() }, nil
}
