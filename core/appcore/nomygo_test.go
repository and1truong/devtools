package appcore

import (
	"os"
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// core is linked into ccviewer and ccweb alike, so it must stay free of the
// desktop framework: it would drag a webview into a server.
func TestCoreDoesNotDependOnMyGo(t *testing.T) {
	cmd := exec.Command("go", "list", "-deps", "-test", "devtools/core/...")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Dir = ".."
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	deps := strings.Fields(string(out))
	if !slices.Contains(deps, "devtools/core/appcore") {
		t.Fatalf("the listing does not hold this package: %d packages", len(deps))
	}
	for _, dep := range deps {
		if strings.HasPrefix(dep, "github.com/egoist/mygo") {
			t.Errorf("core depends on %s", dep)
		}
	}
}
