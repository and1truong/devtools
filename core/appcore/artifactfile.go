package appcore

import (
	"os"
	"path"
	"path/filepath"
	"strings"

	"devtools/core/artifacts"
)

// ArtifactFile checks a path a page gives for a file of the artifact id, below
// items, and returns it cleaned: relative, with "/", ending in "/" for a folder,
// which stands for its index.html. "" is the page of the artifact itself.
// Anything that is not a file of that artifact is artifacts.ErrBadPath. The id
// must be valid.
func ArtifactFile(items, id, rel string) (string, error) {
	if rel == "" {
		return "", nil
	}
	file := path.Clean(rel)
	// Localize refuses what leads out of the folder: "..", an absolute path, a
	// NUL and what the system would not read as a plain relative path. No file
	// of an artifact has a backslash (spec 09 line 35).
	name, err := filepath.Localize(file)
	if err != nil || file == "." || strings.Contains(rel, `\`) {
		return "", artifacts.ErrBadPath
	}
	if strings.HasSuffix(rel, "/") {
		file += "/"
		name = filepath.Join(name, "index.html")
	}
	// As the scheme opens it: os.Root refuses what leads outside it, symlinks
	// included, first for <id> inside items, then for the file inside <id>.
	root, err := os.OpenRoot(items)
	if err != nil {
		return "", artifacts.ErrBadPath
	}
	defer root.Close()
	item, err := root.OpenRoot(id)
	if err != nil {
		return "", artifacts.ErrBadPath
	}
	defer item.Close()
	if info, err := item.Stat(name); err != nil || !info.Mode().IsRegular() {
		return "", artifacts.ErrBadPath
	}
	return file, nil
}
