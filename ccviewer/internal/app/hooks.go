package app

import "github.com/egoist/mygo"

// What test builds (build tag e2e, e2e_canary.go) add. In every other build
// these stay as they are here: nothing (docs/plan/04-security.md R8).
var (
	// e2eServices are bound along with the app's services.
	e2eServices []any
	// e2ePreload is a script for the pages of the app's windows.
	e2ePreload string
	// e2eThrottling is whether the pages of windows slow down while covered:
	// the default of the webview, except in test builds.
	e2eThrottling mygo.BackgroundThrottling
	// observePolicy is told what the window policies were asked, and what
	// they allowed.
	observePolicy = func(kind, url string, allowed bool) {}
	// observePrompt is told of the requests dropped without a question
	// (confirm.go): detail is the link or the name of the download.
	observePrompt = func(kind, detail string) {}
)

// E2EServices returns the services of a test build, to bind. generating is
// whether main() runs only to write the TypeScript client, which has to be that
// of the release app.
func E2EServices(generating bool) []any {
	if generating {
		return nil
	}
	return e2eServices
}
