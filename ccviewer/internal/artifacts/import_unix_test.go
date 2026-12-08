//go:build unix

package artifacts

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A named pipe is refused without being waited for.
func TestImportRefusesPipes(t *testing.T) {
	f := newFixture(t)
	pipe := filepath.Join(t.TempDir(), "pipe.html")
	if err := syscall.Mkfifo(pipe, 0o600); err != nil {
		t.Fatal(err)
	}
	f.refused(pipe, "pipe.html could not be read")

	dir := f.folder("pipes", map[string]string{"index.html": "x"})
	if err := syscall.Mkfifo(filepath.Join(dir, "pipe"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.refused(dir, "symlinks are not allowed: pipe")
}
