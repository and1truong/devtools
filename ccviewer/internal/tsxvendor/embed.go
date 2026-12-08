// Package tsxvendor holds what a TSX artifact needs in the browser: React, the
// libraries it may import, the compiler, Tailwind, the runtime and the wrapper
// page. `make vendor` builds it from ccviewer/tsxvendor into dist/, which is not
// committed; a build of the app without it fails its startup check.
package tsxvendor

import (
	"embed"
	"io/fs"
)

// The README in dist keeps this compiling where nothing was built yet.
//
//go:embed dist
var embedded embed.FS

// Dist returns the bundle built into the program, to be checked with Load.
func Dist() fs.FS {
	dist, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic(err) // "dist" is a valid path
	}
	return dist
}
