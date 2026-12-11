package main

import (
	"embed"
	"io/fs"
)

// dist is the frontend bundle that `make ccweb-web` writes into frontend/dist.
// "all:" keeps the placeholder README.md, so the directive matches on a fresh
// checkout; startup refuses to run without index.html, main.js and main.css.
//
//go:embed all:frontend/dist
var distFiles embed.FS

// embeddedDist returns the bundle with frontend/dist as its root.
func embeddedDist() fs.FS {
	sub, err := fs.Sub(distFiles, "frontend/dist")
	if err != nil {
		// The pattern above guarantees the directory.
		panic(err)
	}
	return sub
}
