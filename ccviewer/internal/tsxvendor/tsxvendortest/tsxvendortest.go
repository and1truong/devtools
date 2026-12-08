// Package tsxvendortest makes small TSX vendor bundles for tests, so that they
// do not depend on `make vendor`.
package tsxvendortest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"testing/fstest"

	"ccviewer/internal/tsxvendor"
)

// Modules are the packages of the bundles made here.
var Modules = []string{"react", "react/jsx-runtime", "react-dom", "react-dom/client", "lucide-react", "recharts"}

// Wrapper is a wrapper page that passes the check.
const Wrapper = `<!doctype html>
<title>__ART_TITLE__</title>
<meta name="artifact-entry" content="__ART_ENTRY__">
<meta name="artifact-tailwind" content="__ART_TAILWIND__">
<script type="importmap">{"imports":{"react":"./vendor/react.js","react/jsx-runtime":"./vendor/react.js","react-dom":"./vendor/react.js","react-dom/client":"./vendor/react.js"}}</script>
<script type="module" src="./vendor/runtime.js"></script>
<div id="root"></div>
`

// Contents returns the files of a bundle that passes the check, by name.
func Contents() map[string]string {
	return map[string]string{
		"lucide-react.js": "export const Camera = 1;",
		"react.js":        "export const version = 1;",
		"recharts.js":     "export const LineChart = 1;",
		"runtime.js":      "export {};",
		"tailwind.js":     "export const createTailwind = 1;",
		"wrapper.html":    Wrapper,
	}
}

// Manifest describes the files as `make vendor` does.
func Manifest(contents map[string]string) tsxvendor.Manifest {
	m := tsxvendor.Manifest{Modules: slices.Clone(Modules), Versions: map[string]string{"react": "19.0.0"}}
	for _, name := range slices.Sorted(maps.Keys(contents)) {
		sum := sha256.Sum256([]byte(contents[name]))
		m.Files = append(m.Files, tsxvendor.File{Name: name, Size: int64(len(contents[name])), SHA256: hex.EncodeToString(sum[:])})
	}
	m.Hash = tsxvendor.Hash(m.Files)
	return m
}

// FS returns the files with their manifest.
func FS(contents map[string]string, m tsxvendor.Manifest) fstest.MapFS {
	data, err := json.Marshal(m)
	if err != nil {
		panic(err) // strings and numbers
	}
	fsys := fstest.MapFS{"manifest.json": {Data: data}}
	for name, content := range contents {
		fsys[name] = &fstest.MapFile{Data: []byte(content)}
	}
	return fsys
}

// Bundle returns a bundle that passes the check.
func Bundle() fstest.MapFS {
	contents := Contents()
	return FS(contents, Manifest(contents))
}
