//go:build unix

package artifacts

import (
	"path/filepath"
	"syscall"
	"testing"
)

// A chosen named pipe is refused, one in a folder left out, neither waited for.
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
	got := f.bothNotes(dir, "Skipped 1 links or special files")
	if files := f.stored(got.Artifact.ID); len(files) != 1 {
		t.Errorf("stored %q", files)
	}
}
