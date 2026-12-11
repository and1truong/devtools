//go:build !probe

package main

import (
	"context"
	"net/http"

	"devtools/core/appcore"
)

// setupProbe is the release build's: there is no recorder and nothing is
// seeded. The recorder is in internal/probe, which only a build with the tag
// probe contains (TestReleaseBuildHasNoProbe).
func setupProbe(context.Context, host, *appcore.Deps, string, int) (func(http.Handler) http.Handler, func(), error) {
	return nil, func() {}, nil
}
