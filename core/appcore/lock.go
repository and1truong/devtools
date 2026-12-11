package appcore

// Exclusive locks on files, which keep two processes off the same data. The
// system drops them when the process ends, however it ends, so a lock file
// left behind means nothing and is never removed: removing it would let two
// processes lock two different files.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrLocked is what a lock reports, wrapped, while someone else holds it.
var ErrLocked = errors.New("locked")

// LockedError says which lock file someone else holds. It wraps ErrLocked.
type LockedError struct{ Path string }

func (e *LockedError) Error() string {
	return fmt.Sprintf("%s is in use by another CC Viewer; quit it first (%s: %s)", filepath.Dir(e.Path), ErrLocked, e.Path)
}

func (e *LockedError) Unwrap() error { return ErrLocked }

// fileLocks are the locks held. They last until Close, or as long as the
// process: the value must stay reachable, as collecting a file closes it.
type fileLocks struct {
	files []*os.File
}

// lock takes the lock of the file at path without waiting, creating the file
// and its directory as needed.
func (l *fileLocks) lock(path string) (err error) {
	// Name the whole path: the system's error may only name a parent of it.
	defer func() {
		if err != nil && !errors.Is(err, ErrLocked) {
			err = fmt.Errorf("lock %s: %w", path, err)
		}
	}()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// os.OpenFile does not let child processes inherit the file, so the
	// claude CLI cannot keep the lock after the app is gone.
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	if err := lockFile(f); err != nil {
		f.Close()
		if errors.Is(err, ErrLocked) {
			return &LockedError{Path: path}
		}
		return err
	}
	l.files = append(l.files, f)
	return nil
}

// Close releases every lock.
func (l *fileLocks) Close() error {
	var errs []error
	for _, f := range l.files {
		errs = append(errs, f.Close())
	}
	l.files = nil
	return errors.Join(errs...)
}
