package macos

import (
	"errors"
	"os"
	"path/filepath"
)

// Trash moves a file to the Trash of the user. It is the sessions.Mover of
// ccweb when no trash directory is configured.
type Trash struct {
	// Path is the command; empty means TrashPath.
	Path string
}

// Move runs `trash <absolute path>`. The path is the one the sessions service
// resolved below the transcripts root.
func (t Trash) Move(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("cannot move to the Trash: the path is not absolute")
	}
	cmd := t.Path
	if cmd == "" {
		cmd = TrashPath
	}
	if _, err := os.Stat(cmd); err != nil {
		return errors.New("cannot move to the Trash: " + cmd + " not found; set CC_TRASH_DIR")
	}
	return run(cmd, path, "cannot move to the Trash")
}
