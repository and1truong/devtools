package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// WR1: listener code lives in ccweb/internal/server only. These checks are
// static: no other package names a function that listens or serves. The spike
// of W0 (cmd/spike) is the one other exception; it is a test tool of its own,
// not part of the program. httptest servers are allowed in test files.

// listeners are the names that open a listener, or serve on one, per package.
var listeners = map[string]func(name string) bool{
	// net.Listener is only a type: startup passes the listener around.
	"net": func(name string) bool { return strings.HasPrefix(name, "Listen") && name != "Listener" },
	"net/http": func(name string) bool {
		return strings.HasPrefix(name, "ListenAndServe") || name == "Serve" || name == "ServeTLS" || name == "Server"
	},
	"net/http/httptest": func(name string) bool {
		return strings.HasPrefix(name, "New") && strings.HasSuffix(name, "Server")
	},
	"net/http/fcgi": func(string) bool { return true },
	"net/rpc":       func(string) bool { return true },
	"crypto/tls":    func(name string) bool { return strings.HasPrefix(name, "Listen") || name == "NewListener" },
}

// listenerUses returns what in the Go source could listen.
func listenerUses(t *testing.T, filename string, src any) []string {
	t.Helper()
	files := token.NewFileSet()
	f, err := parser.ParseFile(files, filename, src, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var uses []string
	imported := map[string]string{} // by the name in this file
	for _, spec := range f.Imports {
		path, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if listeners[path] == nil {
			continue
		}
		name := path[strings.LastIndex(path, "/")+1:]
		if spec.Name != nil {
			name = spec.Name.Name
		}
		if name == "." {
			uses = append(uses, filename+`: dot import of `+path)
			continue
		}
		imported[name] = path
	}
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		x, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		if path, ok := imported[x.Name]; ok && listeners[path](sel.Sel.Name) {
			uses = append(uses, files.Position(sel.Pos()).String()+": "+path+"."+sel.Sel.Name)
		}
		return true
	})
	return uses
}

// allowed reports whether the file may listen: internal/server, and the spike.
func allowed(path string) bool {
	slash := filepath.ToSlash(path)
	return strings.HasPrefix(slash, "internal/server/") || strings.HasPrefix(slash, "cmd/spike/")
}

// Every file of the module and of core, which is linked into it, whatever
// their build tags, tests included.
func TestNoListenOutsideServer(t *testing.T) {
	for root, atLeast := range map[string]int{".": 20, "../core": 50} {
		checked := 0
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != root && (strings.HasPrefix(d.Name(), ".") || path == filepath.Join(root, "build") || path == filepath.Join(root, "frontend")) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") {
				return nil
			}
			checked++
			// core allows nothing; here, the allowed packages.
			if root == "." && allowed(path) {
				return nil
			}
			for _, use := range listenerUses(t, path, nil) {
				if root == "." && strings.HasSuffix(path, "_test.go") && strings.HasPrefix(use[strings.LastIndex(use, ": ")+2:], "net/http/httptest.") {
					continue
				}
				t.Error(use)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if checked < atLeast {
			t.Fatalf("only %d files checked in %s", checked, root)
		}
	}
}

// The check above must be able to fail.
func TestNoListenDetects(t *testing.T) {
	for _, src := range []string{
		`package p; import "net"; var _, _ = net.Listen("tcp", ":0")`,
		`package p; import n "net"; var _ n.ListenConfig`,
		`package p; import "net/http"; var _ = http.ListenAndServe(":0", nil)`,
		`package p; import "net/http"; var _ = &http.Server{}`,
		`package p; import "net/http/httptest"; var _ = httptest.NewTLSServer(nil)`,
		`package p; import . "net"`,
	} {
		if len(listenerUses(t, "x.go", src)) == 0 {
			t.Errorf("not detected: %s", src)
		}
	}
	allowedSrc := `package p; import ("net/http"; "net/http/httptest")
var _ = httptest.NewRequest(http.MethodGet, "/", nil)
var _ = httptest.NewRecorder()`
	if uses := listenerUses(t, "x.go", allowedSrc); len(uses) != 0 {
		t.Errorf("uses = %v", uses)
	}
}

func TestListenerPackagesAreTheAllowedOnes(t *testing.T) {
	for path, want := range map[string]bool{
		"internal/server/server.go":      true,
		"internal/server/events_test.go": true,
		"cmd/spike/main.go":              true,
		"internal/rpc/dispatch.go":       false,
		"internal/services/appinfo.go":   false,
		"internal/macos/open.go":         false,
		"startup.go":                     false,
		"internal/servers/x.go":          false,
	} {
		if allowed(path) != want {
			t.Errorf("allowed(%q) = %v", path, !want)
		}
	}
}
