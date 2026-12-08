package app

import "ccviewer/internal/artifactfs"

// The origins of the app's two schemes, as pages name them. WebView2 serves a
// custom scheme over http under a .localhost name, so they differ on Windows.
// The CSP of index.html lists both forms of the artifact origins on every
// platform (docs/plan/04-security.md R6), which TestOriginsMatchFrontendBuild
// keeps in step.

// FrontendOrigin is the origin of the app's own pages on goos.
func FrontendOrigin(goos string) string {
	if goos == "windows" {
		return "http://mygo.localhost"
	}
	return "mygo://localhost"
}

// ArtifactOrigin is the origin of an artifact on goos, its own (R1). The id
// must be valid.
func ArtifactOrigin(goos string, key artifactfs.OriginKey, id string) string {
	host := key.Host(id)
	if goos == "windows" {
		return "http://" + host + "." + artifactfs.Scheme + ".localhost"
	}
	return artifactfs.Scheme + "://" + host
}

// ArtifactURL is the address of the page of an artifact on goos: the root of
// its folder, on its own origin (R1). The id must be valid.
func ArtifactURL(goos string, key artifactfs.OriginKey, id string) string {
	return ArtifactOrigin(goos, key, id) + "/a/" + id + "/"
}
