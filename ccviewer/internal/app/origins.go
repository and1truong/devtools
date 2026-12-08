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

// ArtifactURL is the address of the page of an artifact on goos: the root of
// its folder, on its own origin (R1). The id must be valid.
func ArtifactURL(goos, id string) string {
	host := artifactfs.Host(id)
	if goos == "windows" {
		return "http://" + host + "." + artifactfs.Scheme + ".localhost/a/" + id + "/"
	}
	return artifactfs.Scheme + "://" + host + "/a/" + id + "/"
}
