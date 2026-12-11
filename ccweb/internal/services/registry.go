package services

import (
	"devtools/core/appcore"
)

// Served returns the services that run on the server, in registration order.
// startup registers exactly these, and TestParity checks them against the
// generated client and rpc-split.json. grants are the paths uploads handed out;
// release is told when an artifact made of one exists.
func Served(deps *appcore.Holder, port int, opener URLOpener, grants *appcore.PathGrants, release func(paths []string)) []any {
	return []any{
		NewAppInfo(deps, port, opener),
		appcore.NewSessions(deps),
		appcore.NewProjects(deps),
		appcore.NewTags(deps),
		appcore.NewInsights(deps),
		NewArtifacts(deps, grants, release),
	}
}
