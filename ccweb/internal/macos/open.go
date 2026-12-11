// Package macos runs the two system commands ccweb needs, by absolute path and
// with an argument list, never through a shell (docs/ccweb/02-security.md
// WR12). The path is a field so that tests run a fake command.
package macos

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"strings"
	"time"

	"devtools/core/redact"
)

// OpenPath and TrashPath are the system commands, used when a Path is empty.
const (
	OpenPath  = "/usr/bin/open"
	TrashPath = "/usr/bin/trash"
)

// commandTimeout bounds a command that should return at once.
const commandTimeout = 30 * time.Second

// Opener opens a link with the default application of the system.
type Opener struct {
	// Path is the command; empty means OpenPath.
	Path string
}

// Open runs `open <url>`. The caller has checked the link (appcore.ExternalURL);
// one that could be read as an option is refused here too.
func (o Opener) Open(url string) error {
	if url == "" || strings.HasPrefix(url, "-") {
		return errors.New("cannot open this link")
	}
	path := o.Path
	if path == "" {
		path = OpenPath
	}
	return run(path, url, "cannot open the link")
}

// run runs path with the one argument and reports a failure with the output
// of the command, redacted and cut short.
func run(path, arg, what string) error {
	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, arg).CombinedOutput()
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrNotExist) || errors.Is(err, exec.ErrNotFound) {
		return fmt.Errorf("%s: %s not found", what, path)
	}
	detail := strings.TrimSpace(string(out))
	if len(detail) > 300 {
		detail = detail[:300] + "..."
	}
	if detail == "" {
		detail = err.Error()
	}
	return errors.New(redact.String(what + ": " + detail))
}
