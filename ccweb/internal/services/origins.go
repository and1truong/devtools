// Package services holds ccweb's own bound services, the ones that cannot be
// ccviewer's: AppInfo (and, from W6, Artifacts), and the web form of origins.
package services

import (
	"strconv"

	"devtools/core/artifactfs"
)

// ArtifactOrigin is the origin of an artifact in a browser: its own host under
// .localhost, on the port of the app (R1). The id must be valid.
func ArtifactOrigin(key artifactfs.OriginKey, port int, id string) string {
	return "http://" + key.Host(id) + ".localhost:" + strconv.Itoa(port)
}

// ArtifactURL is the address of the page of an artifact: the root of its
// folder, on its own origin. The id must be valid.
func ArtifactURL(key artifactfs.OriginKey, port int, id string) string {
	return ArtifactOrigin(key, port, id) + "/a/" + id + "/"
}
