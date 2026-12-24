//go:build !windows

package config

import (
	"os"

	"golang.org/x/sys/unix"
)

// lockFile takes an exclusive lock on f that other processes respect (flock), and returns the
// unlock function. The lock is released when the file is closed, even if unlock is never called.
func lockFile(f *os.File) (func(), error) {
	if err := unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		return nil, err
	}
	return func() { _ = unix.Flock(int(f.Fd()), unix.LOCK_UN) }, nil
}
