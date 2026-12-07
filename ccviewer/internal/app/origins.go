package app

// The origins of the app's two schemes, as pages name them. WebView2 serves a
// custom scheme over http under a .localhost name, so they differ on Windows.
// The frontend build writes FilesBase into the CSP of index.html (Makefile,
// target web), which TestOriginsMatchFrontendBuild keeps in step.

// FrontendOrigin is the origin of the app's own pages on goos.
func FrontendOrigin(goos string) string {
	if goos == "windows" {
		return "http://mygo.localhost"
	}
	return "mygo://localhost"
}

// FilesBase is the base URL of the artifact files on goos.
func FilesBase(goos string) string {
	if goos == "windows" {
		return "http://files.artifact.localhost"
	}
	return "artifact://files"
}
