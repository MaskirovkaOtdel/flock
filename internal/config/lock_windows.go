package config

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFile takes an exclusive lock on f that other processes respect (LockFileEx), and returns
// the unlock function. The lock is released when the file is closed, even if unlock is never
// called.
func lockFile(f *os.File) (func(), error) {
	err := windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK, 0, 0xFFFFFFFF, 0xFFFFFFFF, nil)
	if err != nil {
		return nil, err
	}
	return func() {
		_ = windows.UnlockFileEx(windows.Handle(f.Fd()), 0, 0xFFFFFFFF, 0xFFFFFFFF, nil)
	}, nil
}
