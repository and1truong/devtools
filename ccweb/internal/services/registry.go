package services

import (
	"devtools/core/appcore"
)

// Served returns the services that run on the server, in registration order.
// startup registers exactly these, and TestParity checks them against the
// generated client: a later slice adds its services here and takes their
// methods out of the "pending" list of rpc-split.json.
func Served(deps *appcore.Holder, port int, opener URLOpener) []any {
	return []any{
		NewAppInfo(deps, port, opener),
		appcore.NewSessions(deps),
		appcore.NewProjects(deps),
		appcore.NewTags(deps),
		appcore.NewInsights(deps),
	}
}
