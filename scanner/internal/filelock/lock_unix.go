//go:build !windows

package filelock

import (
	"os"

	"golang.org/x/sys/unix"
)

// TryExclusive locks f until it is closed, or returns immediately if held.
func TryExclusive(f *os.File) error {
	return unix.Flock(int(f.Fd()), unix.LOCK_EX|unix.LOCK_NB)
}
