// Package services holds ccweb's own bound services, the ones that cannot be
// ccviewer's: AppInfo and Artifacts, and the web form of origins.
package services

import (
	"devtools/core/artifactfs"

	"ccweb/internal/artifacthost"
)

// ArtifactOrigin is the origin of an artifact in a browser: its own host under
// .localhost, on the port of the app (R1). The id must be valid.
func ArtifactOrigin(key artifactfs.OriginKey, port int, id string) string {
	return artifacthost.Origin(key.Host(id), port)
}

// ArtifactURL is the address of the page of an artifact: the root of its
// folder, on its own origin. The id must be valid.
func ArtifactURL(key artifactfs.OriginKey, port int, id string) string {
	return artifacthost.URL(key.Host(id), port, id)
}
