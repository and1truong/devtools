package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo"

	"devtools/core/appcore"
)

// The app handles one custom scheme, artifact (docs/plan/04-security.md R1):
// MyGo trusts a top-level page of any handled scheme.

// schemeRegistrations returns the calls in a Go source that register a scheme,
// as "method(first argument)".
func schemeRegistrations(t *testing.T, filename string, src any) []string {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), filename, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		// mygo.Protocol.Handle and HandleFunc, however mygo is imported.
		protocol, ok := sel.X.(*ast.SelectorExpr)
		if ok && protocol.Sel.Name == "Protocol" && strings.HasPrefix(sel.Sel.Name, "Handle") {
			found = append(found, filename+": "+sel.Sel.Name)
		}
		return true
	})
	return found
}

func TestSchemeRegisteredOnce(t *testing.T) {
	var found []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || path == "build" || path == "frontend") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			found = append(found, schemeRegistrations(t, path, nil)...)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"main.go: Handle"}; !slices.Equal(found, want) {
		t.Errorf("scheme registrations = %v, want %v", found, want)
	}
}

// The check above must be able to fail.
func TestSchemeRegistrationDetected(t *testing.T) {
	src := `package p; import m "github.com/egoist/mygo"; func f() { m.Protocol.HandleFunc("x", nil) }`
	if got := schemeRegistrations(t, "x.go", src); len(got) != 1 {
		t.Errorf("found %v", got)
	}
}

func TestSchemeIsArtifact(t *testing.T) {
	if err := registerArtifactScheme(&appcore.Holder{}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { mygo.Protocol.Unhandle("artifact") })
	if !mygo.Protocol.IsHandled("artifact") {
		t.Error("artifact is not handled")
	}
	for _, other := range []string{"app", "files", "thumbs", "ccviewer"} {
		if mygo.Protocol.IsHandled(other) {
			t.Errorf("%s is handled", other)
		}
	}
}
