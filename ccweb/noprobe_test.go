package main

import (
	"os/exec"
	"strings"
	"testing"
)

// R8 (docs/ccweb/02-security.md section 3): dev conveniences only in tagged
// builds. The recorder of the browser probes, and with it the seeding of
// hostile artifacts, is in ccweb/internal/probe, which only a build with the
// tag probe links (the one thing this build adds is probe_on.go).
func TestReleaseBuildHasNoProbe(t *testing.T) {
	deps := func(tags ...string) []string {
		t.Helper()
		args := []string{"list", "-deps", "-f", "{{.ImportPath}}"}
		if len(tags) > 0 {
			args = append(args, "-tags", strings.Join(tags, ","))
		}
		cmd := exec.Command("go", append(args, ".")...)
		cmd.Env = append(goEnv, "CGO_ENABLED=0")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
		}
		return strings.Fields(string(out))
	}
	has := func(list []string) bool {
		for _, path := range list {
			if strings.Contains(path, "internal/probe") {
				return true
			}
		}
		return false
	}
	if has(deps()) {
		t.Error("the default build links ccweb/internal/probe")
	}
	// The test would be vacuous if the probe build did not link it.
	if !has(deps("probe")) {
		t.Error("the probe build does not link ccweb/internal/probe")
	}
}
