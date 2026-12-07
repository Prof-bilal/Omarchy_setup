package filelock

import (
	"os"

	"golang.org/x/sys/windows"
)

// TryExclusive locks f until it is closed, or returns immediately if held.
func TryExclusive(f *os.File) error {
	var region windows.Overlapped
	return windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &region)
}
