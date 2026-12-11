//go:build !windows

package appcore

import (
	"errors"
	"os"
	"syscall"
)

// lockFile takes an exclusive flock on f, without waiting.
func lockFile(f *os.File) error {
	err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return ErrLocked
	}
	return err
}
