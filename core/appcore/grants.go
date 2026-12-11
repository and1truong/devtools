package appcore

// The pages call Inspect and Create with a path, and an artifact can send its
// own files anywhere (docs/plan/04-security.md R10). So a page imports only what
// the user chose: a path the file dialog returned or one dropped on a window of
// the app, both learned in Go (docs/plan/03-gap-decisions.md G11 item 3).

import (
	"errors"
	"io/fs"
	"log"
	"path/filepath"
	"sync"

	"devtools/core/artifacts"
)

// PathGrants are the paths handed out in this process. The zero value grants
// none.
type PathGrants struct {
	mu sync.Mutex
	// leads tells, by cleaned path, what the path led to when it was handed
	// out, every symlink followed; "" when that could not be told.
	leads map[string]string
}

// Add records paths the user chose. It does not wait for anything but the file
// system: a drop is recorded before the page hears of it.
func (g *PathGrants) Add(paths []string) {
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			continue
		}
		p = filepath.Clean(p)
		target, err := filepath.EvalSymlinks(p)
		if err != nil {
			log.Printf("import: a chosen path: %v", err)
			target = ""
		}
		g.mu.Lock()
		if g.leads == nil {
			g.leads = map[string]string{}
		}
		g.leads[p] = target
		g.mu.Unlock()
	}
}

// Check returns the paths, cleaned, or artifacts.ErrBadPath when one of them was
// not handed out, or leads elsewhere than it did then: a file or folder that has
// since become a link, or sits below one, is not what the user chose. New content
// at the same place is, as an editor that saves by renaming makes it.
//
// This looks before the import opens the path, not as it opens it. Whoever can
// swap a link in between can write the user's files, and so can read them too.
func (g *PathGrants) Check(paths []string) ([]string, error) {
	cleaned := make([]string, 0, len(paths))
	for _, p := range paths {
		if !filepath.IsAbs(p) {
			return nil, artifacts.ErrBadPath
		}
		p = filepath.Clean(p)
		g.mu.Lock()
		was, granted := g.leads[p]
		g.mu.Unlock()
		if !granted {
			return nil, artifacts.ErrBadPath
		}
		now, err := filepath.EvalSymlinks(p)
		// What is gone is let through: reading it says that it cannot be read.
		if !errors.Is(err, fs.ErrNotExist) && (err != nil || now != was) {
			return nil, artifacts.ErrBadPath
		}
		cleaned = append(cleaned, p)
	}
	return cleaned, nil
}

// Revoke takes back what Add granted for the paths, once what they led to is
// gone. It ignores a path that was not granted.
func (g *PathGrants) Revoke(paths []string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, p := range paths {
		delete(g.leads, filepath.Clean(p))
	}
}
