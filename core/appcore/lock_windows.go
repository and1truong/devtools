package appcore

import (
	"errors"
	"os"
	"syscall"
	"unsafe"
)

// Resolved on first use: nothing is loaded at package initialization.
var procLockFileEx = syscall.NewLazyDLL("kernel32.dll").NewProc("LockFileEx")

// lockFile takes an exclusive lock on the first byte of f, without waiting.
func lockFile(f *os.File) error {
	const failImmediately, exclusive = 1, 2
	const lockViolation = syscall.Errno(33) // ERROR_LOCK_VIOLATION
	var overlapped syscall.Overlapped
	ok, _, err := procLockFileEx.Call(f.Fd(), failImmediately|exclusive, 0, 1, 0, uintptr(unsafe.Pointer(&overlapped)))
	if ok != 0 {
		return nil
	}
	if errors.Is(err, lockViolation) {
		return ErrLocked
	}
	return err
}
