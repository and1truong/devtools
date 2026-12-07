package sessions

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

// Mover takes a file to the Trash.
type Mover interface {
	Move(path string) error
}

// MoverFunc makes a Mover of a function, such as the system's own trash.
type MoverFunc func(path string) error

// Move calls f.
func (f MoverFunc) Move(path string) error { return f(path) }

// DirMover moves files into a directory, used when one is configured (spec 02
// section 7).
type DirMover struct {
	dir    string
	rename func(from, to string) error
}

// NewDirMover returns a mover into dir, which it creates when needed.
func NewDirMover(dir string) *DirMover { return &DirMover{dir: dir, rename: os.Rename} }

// Move moves the file into the directory under its own name, or with " 2",
// " 3" and so on before the extension when that is taken. Calls must not
// overlap.
func (m *DirMover) Move(path string) error {
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	target, err := freeName(m.dir, filepath.Base(path))
	if err != nil {
		return err
	}
	err = m.rename(path, target)
	if crossDevice(err) {
		return copyAndDelete(path, target)
	}
	return err
}

// freeName returns a path in dir at which nothing exists yet.
func freeName(dir, name string) (string, error) {
	ext := filepath.Ext(name)
	stem := strings.TrimSuffix(name, ext)
	target := filepath.Join(dir, name)
	for n := 2; ; n++ {
		_, err := os.Lstat(target)
		if errors.Is(err, fs.ErrNotExist) {
			return target, nil
		}
		if err != nil {
			return "", err
		}
		target = filepath.Join(dir, fmt.Sprintf("%s %d%s", stem, n, ext))
	}
}

// crossDevice reports whether a rename failed because the two paths are on
// different volumes.
func crossDevice(err error) bool {
	const windowsNotSameDevice = syscall.Errno(17)
	return errors.Is(err, syscall.EXDEV) || runtime.GOOS == "windows" && errors.Is(err, windowsNotSameDevice)
}

// copyAndDelete moves a file to another volume. On failure the file stays at
// from only.
func copyAndDelete(from, to string) (err error) {
	source, err := os.Open(from)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	// O_EXCL: never over a file that is already there.
	copied, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, info.Mode().Perm())
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			os.Remove(to)
		}
	}()
	_, err = io.Copy(copied, source)
	if err == nil {
		err = copied.Sync()
	}
	if closeErr := copied.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chtimes(to, info.ModTime(), info.ModTime())
	}
	if err != nil {
		return err
	}
	source.Close() // Windows cannot remove an open file
	return os.Remove(from)
}
