package app

import (
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"ccviewer/internal/artifactfs"
)

func TestOrigins(t *testing.T) {
	// "h798552d3924a30ba" is the start of the SHA-256 of "spike".
	for goos, want := range map[string][2]string{
		"darwin":  {"mygo://localhost", "artifact://h798552d3924a30ba/a/spike/"},
		"linux":   {"mygo://localhost", "artifact://h798552d3924a30ba/a/spike/"},
		"windows": {"http://mygo.localhost", "http://h798552d3924a30ba.artifact.localhost/a/spike/"},
	} {
		if got := [2]string{FrontendOrigin(goos), ArtifactURL(goos, "spike")}; got != want {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
		a, err1 := url.Parse(ArtifactURL(goos, "one"))
		b, err2 := url.Parse(ArtifactURL(goos, "two"))
		if err1 != nil || err2 != nil || a.Host == b.Host {
			t.Errorf("%s: two artifacts share an origin: %v, %v", goos, a, b)
		}
	}
}

// The one CSP of index.html lets the app frame and show the artifacts of every
// platform, and the web target of the Makefile copies it as it is.
func TestOriginsMatchFrontendBuild(t *testing.T) {
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	page := read("../../frontend/index.html")
	sources := artifactfs.Scheme + ": http://*." + artifactfs.Scheme + ".localhost"
	for _, directive := range []string{"img-src 'self' data: " + sources + ";", "frame-src " + sources + " blob: data:;"} {
		if !strings.Contains(page, directive) {
			t.Errorf("index.html does not have %q", directive)
		}
	}
	makefile := read("../../../Makefile")
	if !strings.Contains(makefile, "cp ccviewer/frontend/index.html ccviewer/frontend/dist/index.html") {
		t.Error("the Makefile does not copy index.html as it is")
	}
	if old := regexp.MustCompile(`CCV_PLATFORM|FILES_BASE`).FindString(makefile + page); old != "" {
		t.Errorf("the build still has %s", old)
	}
}
