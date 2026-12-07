package app

import (
	"os"
	"strings"
	"testing"
)

func TestOrigins(t *testing.T) {
	for goos, want := range map[string][2]string{
		"darwin":  {"mygo://localhost", "artifact://files"},
		"linux":   {"mygo://localhost", "artifact://files"},
		"windows": {"http://mygo.localhost", "http://files.artifact.localhost"},
	} {
		if got := [2]string{FrontendOrigin(goos), FilesBase(goos)}; got != want {
			t.Errorf("%s: %v, want %v", goos, got, want)
		}
	}
}

// The CSP of index.html names FilesBase through a placeholder that the web
// target of the Makefile fills in.
func TestOriginsMatchFrontendBuild(t *testing.T) {
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	const placeholder = "__CCV_FILES_BASE__"
	if page := read("../../frontend/index.html"); !strings.Contains(page, placeholder) {
		t.Errorf("index.html has no %s", placeholder)
	}
	makefile := read("../../../Makefile")
	choice := "FILES_BASE := $(if $(filter windows,$(CCV_PLATFORM))," + FilesBase("windows") + "," + FilesBase("darwin") + ")"
	if !strings.Contains(makefile, choice) {
		t.Errorf("the Makefile does not have %q", choice)
	}
	if !strings.Contains(makefile, "s|"+placeholder+"|$(FILES_BASE)|g") {
		t.Error("the Makefile does not fill the placeholder in")
	}
}
